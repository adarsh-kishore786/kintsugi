package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/genai"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/tools"
	"github.com/adarsh-kishore786/kintsugi/sim"
)

type attackConfig struct {
	Root            string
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
	Failures        []tools.ScheduleResult
	NovelAtoms      []string
	History         []string
	ArchiveDirs     []string
	NextSeq         int
	submitted       *atomic.Int64
	admitted        *atomic.Int64
	admitMu         *sync.Mutex
}

type attackOutcome struct {
	Records       []attemptRecord
	Admitted      []tools.ScheduleResult
	AdmittedFiles []string
}

// runAttackFanout runs `Fanout` attack attempts in parallel, modes
// round-robin (hypothesis, mutation, swarm). Each attempt is an ADK
// LlmAgent with the read_store_file tool; orchestration of the cycle
// lives in cycle.go.
func runAttackFanout(ctx context.Context, cfg attackConfig) attackOutcome {
	modes := []string{"hypothesis", "mutation", "swarm"}
	var submitted, admitted atomic.Int64
	cfg.submitted = &submitted
	cfg.admitted = &admitted
	admMu := sync.Mutex{}
	cfg.admitMu = &admMu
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
		allowed = swarmFaultSubset(limitFaultKinds, cfg.Cycle, idx)
	}
	userPrompt, err := attackUserPrompt(attackInput{
		StoreDir:      cfg.StoreDir,
		Suite:         cfg.SuiteEntries,
		NearMisses:    cfg.NearMissEntries,
		Generation:    cfg.Cycle,
		Mode:          mode,
		AllowedFaults: allowed,
		Failures:      cfg.Failures,
		NovelAtoms:    cfg.NovelAtoms,
		History:       cfg.History,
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
	modelSeq := 0

	for round := 0; round < 2 && !found; round++ {
		rec = baseRec
		rec.AttemptID = fmt.Sprintf("attack-g%d-%d-r%d", cfg.Cycle, idx+1, round)
		rec.Turn = round + 1

		var captured *model.LLMResponse
		var captureErr error
		var finalRec attemptRecord
		readTool, toolErr := functiontool.New(functiontool.Config{
			Name:        "read_store_file",
			Description: "Read one file under store/ (e.g. store/step.go).",
		}, func(_ agent.Context, in readStoreFileArgs) (readStoreFileResult, error) {
			return readStoreFile(cfg.StoreDir, in)
		})
		if toolErr != nil {
			rec.Error = toolErr.Error()
			res.Records = append(res.Records, rec)
			break
		}
		agWithCB, cbErr := llmagent.New(llmagent.Config{
			Name:        fmt.Sprintf("attack_agent_%d_%d_%d", cfg.Cycle, idx+1, round),
			Description: "Proposes adversarial fault schedules for the replicated store.",
			Model:       m,
			InstructionProvider: func(agent.ReadonlyContext) (string, error) {
				return attackSystemPrompt(), nil
			},
			Tools:                 []tool.Tool{readTool},
			GenerateContentConfig: genCfg,
			AfterModelCallbacks: []llmagent.AfterModelCallback{
				func(_ agent.Context, resp *model.LLMResponse, respErr error) (*model.LLMResponse, error) {
					if respErr != nil {
						captured = resp
						captureErr = respErr
						return resp, respErr
					}
					modelSeq++
					filled := fillModelRecord(baseRec, resp)
					filled.AttemptID = fmt.Sprintf("attack-g%d-%d-m%d", cfg.Cycle, idx+1, modelSeq)
					filled.Turn = modelSeq
					if len(filled.ToolNames) > 0 {
						res.Records = append(res.Records, filled)
						return resp, respErr
					}
					captured = resp
					finalRec = filled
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
		for _, e := range rr.Run(ctx, userID, sessionID+fmt.Sprintf("-r%d", round), genai.NewContentFromText(message, "user"), agent.RunConfig{MaxLLMCalls: 8}) {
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
		rec = finalRec
		rec.AttemptID = fmt.Sprintf("attack-g%d-%d-r%d", cfg.Cycle, idx+1, round)
		rec.Turn = round + 1
		text := responseText(captured)
		rec.Patch = text

		p, s, perr := parseProposalAndValidate(text, cfg.Tools, cfg.Cycle, cfg.submitted, cfg.admitted)
		if perr == nil && mode == "swarm" && len(allowed) > 0 {
			if bad := outsideSubset(s, allowed); bad != "" {
				perr = fmt.Errorf("swarm mode allows only fault kinds %v; schedule uses %q", allowed, bad)
			}
		}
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
	if v.MinimizedJSON != "" {
		var minSched sim.Schedule
		if err := json.Unmarshal([]byte(v.MinimizedJSON), &minSched); err == nil {
			// Admit the minimized schedule only when it still passes the
			// admission validator (non-degeneracy floor); otherwise keep the
			// original. The minimized form still improves the heal prompt.
			if err := cfg.Tools.Validate(minSched, tools.ValidateContext{}); err == nil {
				sched = minSched
				if rawMin, err := json.MarshalIndent(sched, "", "  "); err == nil {
					raw = append(rawMin, '\n')
					// Persist the minimized form so the discrimination
					// filter below evaluates exactly what gets admitted.
					_ = os.WriteFile(propPath, raw, 0o644)
				}
			}
		}
	}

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

	// POET-style discrimination filter: when archived store variants exist,
	// at least one of them must pass this schedule (not-too-hard); the
	// current store fails it (not-too-easy) by construction.
	if len(cfg.ArchiveDirs) > 0 {
		passers := 0
		for _, dir := range cfg.ArchiveDirs {
			rs, err := cfg.Tools.RunSuite(dir, []string{propPath})
			if err == nil && len(rs) == 1 && rs[0].Pass {
				passers++
			}
		}
		if passers == 0 {
			last.Rejection = "undiscriminating"
			last.Detail = "all archived store variants fail this schedule (too hard); not admitted"
			return res
		}
	}

	// Admission goes through the infra door: write the proposal
	// envelope (schedule + provenance) into proposals/, then let
	// Tools.Admit validate, dedup, quota-check, write to suites/train and
	// append the manifest line. Serialized across the fan-out (the door
	// reads and appends the manifest).
	root := cfg.Root
	if root == "" {
		root = filepath.Dir(filepath.Dir(cfg.SuiteDir))
	}
	schedRaw, merr := json.Marshal(sched)
	if merr != nil {
		last.Error = "admit: " + merr.Error()
		return res
	}
	envelope := map[string]any{
		"hypothesis":         last.Hypothesis,
		"targeted_invariant": last.Invariant,
		"attempt_id":         rec.AttemptID,
		"mode":               rec.Mode,
		"schedule":           json.RawMessage(schedRaw),
	}
	envRaw, merr := json.MarshalIndent(envelope, "", "  ")
	if merr != nil {
		last.Error = "admit: " + merr.Error()
		return res
	}
	envDir := filepath.Join(root, "proposals")
	if err := os.MkdirAll(envDir, 0o755); err != nil {
		last.Error = "admit: " + err.Error()
		return res
	}
	envPath := filepath.Join(envDir, rec.AttemptID+".json")
	if err := os.WriteFile(envPath, append(envRaw, '\n'), 0o644); err != nil {
		last.Error = "admit: " + err.Error()
		return res
	}
	var admitRes tools.AdmitResult
	var admErr error
	if cfg.admitMu != nil {
		cfg.admitMu.Lock()
		admitRes, admErr = cfg.Tools.Admit(envPath, cfg.Cycle)
		cfg.admitMu.Unlock()
	} else {
		admitRes, admErr = cfg.Tools.Admit(envPath, cfg.Cycle)
	}
	if admErr != nil {
		last.Error = "admit: " + admErr.Error()
		return res
	}
	if cfg.admitted != nil {
		cfg.admitted.Add(1)
	}
	last.ScheduleFile = admitRes.File
	last.Target = admitRes.File
	v.Schedule = admitRes.File
	last.Violation = true
	last.Accepted = true
	last.Invariant = v.Invariant
	last.SuitePassed = 0
	last.Detail = fmt.Sprintf("%s op=%d trace_line=%d: %s", v.Invariant, v.Op, v.TraceLine, v.Detail)
	res.AdmittedPath = admitRes.Path
	res.AdmittedResult = &v
	return res
}

// readStoreFile reads one file under the store directory, path-safe.
func readStoreFile(storeDir string, in readStoreFileArgs) (readStoreFileResult, error) {
	clean := filepath.Clean(strings.TrimPrefix(in.Path, "./"))
	clean = strings.TrimPrefix(clean, "store/")
	if clean == "" || strings.HasPrefix(clean, "..") || strings.Contains(clean, "/") {
		msg := fmt.Sprintf("error: invalid store file path %q", in.Path)
		return readStoreFileResult{Path: in.Path, Content: msg}, nil
	}
	raw, err := os.ReadFile(filepath.Join(storeDir, clean))
	if err != nil {
		return readStoreFileResult{Path: in.Path, Content: "error: " + err.Error()}, nil
	}
	return readStoreFileResult{Path: "store/" + clean, Content: truncate(string(raw), 12000)}, nil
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

func parseProposalAndValidate(content string, tr tools.Tools, generation int, submitted, admitted *atomic.Int64) (attackProposal, sim.Schedule, error) {
	prop, err := parseAttackProposal(content)
	if err != nil {
		return prop, sim.Schedule{}, err
	}
	var sched sim.Schedule
	if err := json.Unmarshal(prop.Schedule, &sched); err != nil {
		return prop, sched, fmt.Errorf("schedule JSON: %w", err)
	}
	sub := int64(0)
	if submitted != nil {
		sub = submitted.Add(1)
	}
	adm := int64(0)
	if admitted != nil {
		adm = admitted.Load()
	}
	if err := tr.Validate(sched, tools.ValidateContext{Generation: generation, Submitted: int(sub), Admitted: int(adm)}); err != nil {
		return prop, sched, err
	}
	return prop, sched, nil
}

// outsideSubset returns the first fault kind in sched not present in
// allowed (empty string when all faults are allowed).
func outsideSubset(sched sim.Schedule, allowed []string) string {
	set := map[string]bool{}
	for _, k := range allowed {
		set[k] = true
	}
	for _, ev := range sched.Events {
		if ev.Fault != nil && !set[ev.Fault.Kind] {
			return ev.Fault.Kind
		}
	}
	return ""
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
	sort.Strings(out)
	return out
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
