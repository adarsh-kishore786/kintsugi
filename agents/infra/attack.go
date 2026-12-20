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
	Root          string
	Tools         tools.Tools
	Client        *nexusClient
	ResultsDir    string
	SuiteDir      string
	NearMissDir   string
	StoreDir      string
	Branch        string
	Cycle         int
	Fanout        int
	MaxTokens     int
	MaxModelCalls int
	Temperature   float64
	Failures      []tools.ScheduleResult
	AttackHistory []string
	ArchiveDirs   []string
	NextSeq       int
	submitted     *atomic.Int64
	admitted      *atomic.Int64
	admitMu       *sync.Mutex
}

type attackOutcome struct {
	Records       []attemptRecord
	Admitted      []tools.ScheduleResult
	AdmittedFiles []string
}

// runAttackFanout runs `Fanout` attack attempts in parallel, modes
// round-robin (hypothesis, mutation, swarm). Each attempt is an ADK
// LlmAgent with tools; orchestration of the cycle lives in cycle.go.
// Target cells come from the deterministic cell ledger.
func runAttackFanout(ctx context.Context, cfg attackConfig) attackOutcome {
	modes := []string{"hypothesis", "mutation", "swarm"}
	var submitted, admitted atomic.Int64
	cfg.submitted = &submitted
	cfg.admitted = &admitted
	admMu := sync.Mutex{}
	cfg.admitMu = &admMu
	ledger := loadCellLedger(cfg.ResultsDir)
	cells := assignCells(ledger, cfg.Fanout)
	coverage := invariantCoverage(ledger)
	results := make([]attackAttemptResult, cfg.Fanout)
	var wg sync.WaitGroup
	for i := 0; i < cfg.Fanout; i++ {
		i := i
		mode := modes[i%len(modes)]
		cell := cells[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = runAttackAttempt(ctx, cfg, i, mode, cell, ledger, coverage)
		}()
	}
	wg.Wait()

	// Update the cell ledger in slot order (deterministic).
	for _, r := range results {
		if r.Cell == "" {
			continue
		}
		st := ledger[r.Cell]
		st.Cell = r.Cell
		st.Attempts++
		st.LastGen = cfg.Cycle
		if r.AdmittedResult != nil {
			st.Admitted++
			if r.ScheduleFile != "" {
				st.BestFile = r.ScheduleFile
			}
		}
		if r.LastFile != "" {
			st.LastFile = r.LastFile
		}
		ledger[r.Cell] = st
	}
	_ = saveCellLedger(cfg.ResultsDir, ledger)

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
	Cell           string
	ScheduleFile   string
	LastFile       string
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

func invariantCoverage(ledger map[string]cellStats) map[string]int {
	out := map[string]int{}
	for key, st := range ledger {
		if i := strings.IndexByte(key, '|'); i > 0 {
			out[key[:i]] += st.Admitted
		}
	}
	return out
}

func runAttackAttempt(ctx context.Context, cfg attackConfig, idx int, mode string, cell attackCell, ledger map[string]cellStats, coverage map[string]int) attackAttemptResult {
	var res attackAttemptResult
	res.Cell = cell.Key
	baseRec := attemptRecord{
		Kind:   "attack",
		Cycle:  cfg.Cycle,
		Branch: cfg.Branch,
		Mode:   mode,
		Cell:   cell.Key,
		Model:  "auto",
	}

	allowed := []string(nil)
	if mode == "swarm" {
		if !cell.Free && len(cell.Faults) > 0 {
			allowed = append([]string(nil), cell.Faults...)
		} else {
			allowed = swarmFaultSubset(limitFaultKinds, cfg.Cycle, idx)
		}
	}
	var parent *suiteEntry
	if mode == "mutation" {
		parent = pickParent(cell, ledger, cfg.SuiteDir, cfg.NearMissDir)
	}
	var oneFailure *tools.ScheduleResult
	if !cell.Free && cell.Invariant != "" {
		for i := range cfg.Failures {
			if cfg.Failures[i].Invariant == cell.Invariant {
				f := cfg.Failures[i]
				oneFailure = &f
				break
			}
		}
	}
	userPrompt, err := attackUserPrompt(attackInput{
		StoreDir:      cfg.StoreDir,
		Generation:    cfg.Cycle,
		Mode:          mode,
		AllowedFaults: allowed,
		Cell:          cell,
		Parent:        parent,
		Failure:       oneFailure,
		Coverage:      coverage,
		RecentAttacks: cfg.AttackHistory,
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
	if temp := modeTemperature(mode, cfg.Temperature); temp >= 0 {
		t := float32(temp)
		genCfg.Temperature = &t
	}

	userID := "kintsugi"
	sessionID := fmt.Sprintf("attack-g%d-%d", cfg.Cycle, idx+1)

	maxCalls := cfg.MaxModelCalls
	if maxCalls <= 0 {
		maxCalls = 12
	}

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
		readSchedTool, toolErr := functiontool.New(functiontool.Config{
			Name:        "read_schedule",
			Description: "Read the JSON of one schedule from the train suite or the near-miss pool.",
		}, func(_ agent.Context, in readScheduleArgs) (readScheduleResult, error) {
			return readAttackSchedule(cfg.SuiteDir, cfg.NearMissDir, in.Schedule), nil
		})
		if toolErr != nil {
			rec.Error = toolErr.Error()
			res.Records = append(res.Records, rec)
			break
		}
		listTool, toolErr := functiontool.New(functiontool.Config{
			Name:        "list_schedules",
			Description: "List schedule names in the train suite and the near-miss pool.",
		}, func(_ agent.Context, _ listVerdictsArgs) (listSchedulesResult, error) {
			return listAttackSchedules(cfg.SuiteDir, cfg.NearMissDir), nil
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
			Tools:                 []tool.Tool{readTool, readSchedTool, listTool},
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
			AfterToolCallbacks: []llmagent.AfterToolCallback{
				func(_ agent.Context, _ tool.Tool, _, result map[string]any, err error) (map[string]any, error) {
					if err == nil && result != nil {
						result["budget"] = attackBudgetNote(modelSeq, maxCalls)
					}
					return result, err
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
		for _, e := range rr.Run(ctx, userID, sessionID+fmt.Sprintf("-r%d", round), genai.NewContentFromText(message, "user"), agent.RunConfig{MaxLLMCalls: maxCalls}) {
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
		res.LastFile = name
		last.Rejection = "no_violation"
		last.Detail = "schedule passed on current store (near-miss)"
		return res
	}
	if v.Invariant == "liveness-floor" {
		last.Rejection = "liveness_floor"
		last.Detail = "liveness-floor is system-checked, not an attack target; schedule not admitted"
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
	res.ScheduleFile = admitRes.File
	res.LastFile = admitRes.File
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

// attackBudgetNote reports model calls used in one attack round. The
// harness appends it to every attack tool response so the agent proposes
// its JSON schedule before the cap.
func attackBudgetNote(used, max int) string {
	if max <= 0 {
		max = 1
	}
	switch {
	case used >= max-1:
		return fmt.Sprintf("budget: %d/%d model calls used - last call before the cap: return your JSON proposal now", used, max)
	case used > max/2:
		return fmt.Sprintf("budget: %d/%d model calls used - start converging; return your JSON proposal in your next reply", used, max)
	default:
		return fmt.Sprintf("budget: %d/%d model calls used - tools run freely; keep exploring while you need evidence", used, max)
	}
}

// modeTemperature returns the sampling temperature for one attack mode.
// A non-negative CLI override wins; otherwise each mode has its own default.
func modeTemperature(mode string, override float64) float64 {
	if override >= 0 {
		return override
	}
	switch mode {
	case "mutation":
		return 0.6
	case "hypothesis":
		return 0.9
	case "swarm":
		return 1.2
	}
	return -1
}

type listSchedulesResult struct {
	Schedules []string `json:"schedules"`
}

func findAttackSchedule(suiteDir, nearMissDir, name string) (string, bool) {
	sched := filepath.Base(name)
	for _, dir := range []string{suiteDir, nearMissDir} {
		path := filepath.Join(dir, sched)
		if raw, err := os.ReadFile(path); err == nil {
			return compactJSON(raw), true
		}
	}
	return "", false
}

func readAttackSchedule(suiteDir, nearMissDir, name string) readScheduleResult {
	content, ok := findAttackSchedule(suiteDir, nearMissDir, name)
	if !ok {
		return readScheduleResult{
			Schedule: filepath.Base(name),
			Content:  fmt.Sprintf("error: unknown schedule %q; call list_schedules for names", filepath.Base(name)),
		}
	}
	return readScheduleResult{Schedule: filepath.Base(name), Content: content}
}

func listAttackSchedules(suiteDir, nearMissDir string) listSchedulesResult {
	seen := map[string]bool{}
	var out []string
	for _, dir := range []string{suiteDir, nearMissDir} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			if !seen[e.Name()] {
				seen[e.Name()] = true
				out = append(out, e.Name())
			}
		}
	}
	sort.Strings(out)
	return listSchedulesResult{Schedules: out}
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
	if !isAttackableInvariant(prop.TargetedInvariant) {
		return prop, sim.Schedule{}, fmt.Errorf("targeted_invariant %q is not attackable: liveness-floor is checked by the system and must not be attacked; choose one of %v", prop.TargetedInvariant, attackableInvariants)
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
