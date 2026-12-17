package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/adarsh-kishore786/kintsugi/agents/tools"
	"github.com/adarsh-kishore786/kintsugi/sim"
)

// contractFaultKinds are the fault kinds the simulator supports
// (sim/contract.md). Swarm mode picks a subset of these.
var contractFaultKinds = []string{"crash", "delay", "drop", "duplicate", "heal", "partition", "reorder", "restart"}

type attackConfig struct {
	Tools           tools.Tools
	Client          *nexusClient
	ResultsDir      string
	SuiteDir        string
	NearMissDir     string
	StoreDir        string
	Branch          string
	Cycle           int
	Fanout          int
	MaxTokens       int
	Temperature     float64
	SuiteEntries    []suiteEntry
	NearMissEntries []suiteEntry
	NextSeq         int
}

type attackOutcome struct {
	Records       []attemptRecord
	Admitted      []tools.ScheduleResult
	AdmittedFiles []string
}

// runAttackFanout runs `Fanout` attack attempts in parallel, modes
// round-robin (hypothesis, mutation, swarm). Each attempt is an ADK
// LlmAgent with no tools; orchestration of the cycle lives in cycle.go.
func runAttackFanout(ctx context.Context, cfg attackConfig) attackOutcome {
	modes := []string{"hypothesis", "mutation", "swarm"}
	results := make([]attackAttemptResult, cfg.Fanout)
	var wg sync.WaitGroup
	for i := 0; i < cfg.Fanout; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = runAttackAttempt(ctx, cfg, i, modes[i%len(modes)])
		}()
	}
	wg.Wait()

	var out attackOutcome
	for _, r := range results {
		out.Records = append(out.Records, r.Records...)
		if r.AdmittedResult != nil {
			out.Admitted = append(out.Admitted, *r.AdmittedResult)
			out.AdmittedFiles = append(out.AdmittedFiles, r.AdmittedPath)
		}
	}
	return out
}

type attackAttemptResult struct {
	Records        []attemptRecord
	AdmittedPath   string
	AdmittedResult *tools.ScheduleResult
}

// attackProposal is the JSON shape an attack agent must return.
type attackProposal struct {
	Hypothesis        string          `json:"hypothesis"`
	TargetedInvariant string          `json:"targeted_invariant"`
	Schedule          json.RawMessage `json:"schedule"`
}

func parseAttackProposal(content string) (attackProposal, error) {
	text := strings.ReplaceAll(content, "\r\n", "\n")
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return attackProposal{}, fmt.Errorf("no JSON object in response")
	}
	obj := text[start : end+1]
	var prop attackProposal
	if err := json.Unmarshal([]byte(obj), &prop); err != nil {
		return attackProposal{}, fmt.Errorf("proposal JSON: %w", err)
	}
	if len(prop.Schedule) == 0 {
		return attackProposal{}, fmt.Errorf("proposal has no schedule")
	}
	return prop, nil
}

func runAttackAttempt(ctx context.Context, cfg attackConfig, idx int, mode string) attackAttemptResult {
	var res attackAttemptResult
	baseRec := attemptRecord{
		Kind:   "attack",
		Cycle:  cfg.Cycle,
		Branch: cfg.Branch,
		Mode:   mode,
		Model:  "auto",
	}

	allowed := []string(nil)
	if mode == "swarm" {
		allowed = swarmFaultSubset(contractFaultKinds, cfg.Cycle, idx)
	}
	userPrompt, err := attackUserPrompt(attackInput{
		StoreDir:      cfg.StoreDir,
		Suite:         cfg.SuiteEntries,
		NearMisses:    cfg.NearMissEntries,
		Generation:    cfg.Cycle,
		Mode:          mode,
		AllowedFaults: allowed,
	})
	if err != nil {
		rec := baseRec
		rec.AttemptID = fmt.Sprintf("attack-g%d-%d-r0", cfg.Cycle, idx+1)
		rec.Error = err.Error()
		res.Records = append(res.Records, rec)
		return res
	}

	m := newNexusModel("auto", cfg.Client)
	genCfg := &genai.GenerateContentConfig{MaxOutputTokens: int32(cfg.MaxTokens)}
	if cfg.Temperature >= 0 {
		t := float32(cfg.Temperature)
		genCfg.Temperature = &t
	}

	userID := "kintsugi"
	sessionID := fmt.Sprintf("attack-g%d-%d", cfg.Cycle, idx+1)

	message := userPrompt
	var sched sim.Schedule
	found := false
	var rec attemptRecord

	for round := 0; round < 2 && !found; round++ {
		rec = baseRec
		rec.AttemptID = fmt.Sprintf("attack-g%d-%d-r%d", cfg.Cycle, idx+1, round)
		rec.Turn = round + 1

		var captured *model.LLMResponse
		var captureErr error
		agWithCB, cbErr := llmagent.New(llmagent.Config{
			Name:        fmt.Sprintf("attack_agent_%d_%d_%d", cfg.Cycle, idx+1, round),
			Description: "Proposes adversarial fault schedules for the replicated store.",
			Model:       m,
			InstructionProvider: func(agent.ReadonlyContext) (string, error) {
				return attackSystemPrompt(), nil
			},
			GenerateContentConfig: genCfg,
			AfterModelCallbacks: []llmagent.AfterModelCallback{
				func(_ agent.Context, resp *model.LLMResponse, respErr error) (*model.LLMResponse, error) {
					captured = resp
					captureErr = respErr
					return resp, respErr
				},
			},
		})
		if cbErr != nil {
			rec.Error = cbErr.Error()
			res.Records = append(res.Records, rec)
			break
		}
		rr, rrErr := runner.New(runner.Config{
			AppName:           "kintsugi",
			Agent:             agWithCB,
			SessionService:    session.InMemoryService(),
			AutoCreateSession: true,
		})
		if rrErr != nil {
			rec.Error = rrErr.Error()
			res.Records = append(res.Records, rec)
			break
		}
		var runErr error
		for _, e := range rr.Run(ctx, userID, sessionID+fmt.Sprintf("-r%d", round), genai.NewContentFromText(message, "user"), agent.RunConfig{MaxLLMCalls: 4}) {
			if e != nil {
				runErr = e
				break
			}
		}
		if runErr != nil {
			rec.Error = runErr.Error()
			res.Records = append(res.Records, rec)
			break
		}
		if captureErr != nil {
			rec.Error = captureErr.Error()
			res.Records = append(res.Records, rec)
			break
		}
		if captured == nil {
			rec.Error = "no model response"
			res.Records = append(res.Records, rec)
			break
		}
		rec = fillModelRecord(rec, captured)
		text := responseText(captured)
		rec.Patch = text

		p, s, perr := parseProposalAndValidate(text, cfg.Tools)
		if perr == nil {
			sched, found = s, true
			rec.Hypothesis = p.Hypothesis
			rec.Invariant = p.TargetedInvariant
			res.Records = append(res.Records, rec)
			break
		}
		rec.Rejection = "invalid_schedule"
		rec.Detail = perr.Error()
		res.Records = append(res.Records, rec)
		message = "Proposal rejected by the validator: " + perr.Error() + "\nReturn ONLY a corrected JSON object with the same shape."
	}
	if !found {
		return res
	}

	name := fmt.Sprintf("attack-%03d.json", cfg.NextSeq+idx)
	raw, err := json.MarshalIndent(sched, "", "  ")
	if err != nil {
		return res
	}
	raw = append(raw, '\n')

	propDir := filepath.Join(cfg.ResultsDir, "proposals")
	if err := os.MkdirAll(propDir, 0o755); err != nil {
		return res
	}
	propPath := filepath.Join(propDir, name)
	if err := os.WriteFile(propPath, raw, 0o644); err != nil {
		return res
	}
	verdicts, err := cfg.Tools.RunSuite(cfg.StoreDir, []string{propPath})
	if err != nil || len(verdicts) != 1 {
		if err == nil {
			err = fmt.Errorf("attack eval returned %d verdicts", len(verdicts))
		}
		if len(res.Records) > 0 {
			res.Records[len(res.Records)-1].Error = err.Error()
		}
		return res
	}
	v := verdicts[0]

	last := &res.Records[len(res.Records)-1]
	last.ScheduleFile = name
	last.ScheduleJSON = string(raw)
	last.SuiteTotal = 1
	last.Target = name

	if v.Pass {
		if err := os.MkdirAll(cfg.NearMissDir, 0o755); err == nil {
			_ = os.WriteFile(filepath.Join(cfg.NearMissDir, name), raw, 0o644)
		}
		last.Rejection = "no_violation"
		last.Detail = "schedule passed on current store (near-miss)"
		return res
	}

	admittedPath, err := cfg.Tools.Admit(cfg.SuiteDir, sched, name)
	if err != nil {
		last.Error = "admit: " + err.Error()
		return res
	}
	last.Violation = true
	last.Accepted = true
	last.Invariant = v.Invariant
	last.SuitePassed = 0
	last.Detail = fmt.Sprintf("%s op=%d trace_line=%d: %s", v.Invariant, v.Op, v.TraceLine, v.Detail)
	res.AdmittedPath = admittedPath
	res.AdmittedResult = &v
	return res
}

func responseText(resp *model.LLMResponse) string {
	if resp.Content == nil {
		return ""
	}
	var parts []string
	for _, p := range resp.Content.Parts {
		if p != nil && p.Text != "" {
			parts = append(parts, p.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func parseProposalAndValidate(content string, tr tools.Tools) (attackProposal, sim.Schedule, error) {
	prop, err := parseAttackProposal(content)
	if err != nil {
		return prop, sim.Schedule{}, err
	}
	var sched sim.Schedule
	if err := json.Unmarshal(prop.Schedule, &sched); err != nil {
		return prop, sched, fmt.Errorf("schedule JSON: %w", err)
	}
	if err := tr.Validate(sched); err != nil {
		return prop, sched, err
	}
	return prop, sched, nil
}

func swarmFaultSubset(faultKinds []string, cycle, idx int) []string {
	if len(faultKinds) == 0 {
		return nil
	}
	kinds := append([]string(nil), faultKinds...)
	rng := rand.New(rand.NewPCG(uint64(cycle*1000+idx*17+7), 0x5eed))
	rng.Shuffle(len(kinds), func(i, j int) { kinds[i], kinds[j] = kinds[j], kinds[i] })
	n := len(kinds) / 2
	if n < 1 {
		n = 1
	}
	out := append([]string(nil), kinds[:n]...)
	sortStrings(out)
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func attackSummary(rec attemptRecord) string {
	if rec.Error != "" {
		return fmt.Sprintf("%s mode=%s model=%s ERROR: %s", rec.AttemptID, rec.Mode, rec.ModelServed, truncate(rec.Error, 160))
	}
	if rec.Violation {
		return fmt.Sprintf("%s mode=%s model=%s → VIOLATION admitted %s (%s)", rec.AttemptID, rec.Mode, rec.ModelServed, rec.ScheduleFile, truncate(rec.Detail, 160))
	}
	if rec.Rejection != "" {
		return fmt.Sprintf("%s mode=%s model=%s → rejected (%s): %s", rec.AttemptID, rec.Mode, rec.ModelServed, rec.Rejection, truncate(rec.Detail, 160))
	}
	return fmt.Sprintf("%s mode=%s model=%s → ok", rec.AttemptID, rec.Mode, rec.ModelServed)
}
