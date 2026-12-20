package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/genai"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/quality"
	"github.com/adarsh-kishore786/kintsugi/agents/infra/tools"
)

// healConfig is everything one bounded-turn heal agent run needs.
type healConfig struct {
	Tools         tools.Tools
	Client        *nexusClient
	ResultsDir    string
	SuiteDir      string
	SuitePaths    []string
	StoreDir      string // the cycle worktree's store/ directory
	Branch        string
	Cycle         int
	Failures      []tools.ScheduleResult
	PrevPassing   map[string]bool
	PrevPassed    int
	Total         int
	Accepted      []acceptedNote
	Failed        []failedNote
	MaxPatches    int
	MaxModelCalls int
	ForceRewrite  bool
	Refactor      bool
	MaxTokens     int
	Temperature   float64
}

type healOutcome struct {
	Accepted        bool
	RefactorAttempt bool
	Patch           *tools.Patch
	Outcome         tools.Outcome
	AcceptedNote    *acceptedNote
	Failed          []failedNote
	PatchAttempts   int
	ToolCalls       int
	LastRejection   string
	LastDetail      string
}

// ---------------------------------------------------------------------
// Function tool argument/result types
// ---------------------------------------------------------------------

type replayArgs struct {
	Schedule string `json:"schedule"`
}

type replayResult struct {
	Schedule  string   `json:"schedule"`
	Pass      bool     `json:"pass"`
	Invariant string   `json:"invariant,omitempty"`
	Op        int      `json:"op,omitempty"`
	TraceLine int      `json:"trace_line,omitempty"`
	Detail    string   `json:"detail,omitempty"`
	Prefix    []string `json:"prefix,omitempty"`
	Trace     []string `json:"trace,omitempty"`
	Truncated bool     `json:"truncated,omitempty"`
}

type readScheduleArgs struct {
	Schedule string `json:"schedule"`
}

type readScheduleResult struct {
	Schedule string `json:"schedule"`
	Content  string `json:"content"`
}

type listVerdictsArgs struct{}

type verdictLine struct {
	Schedule  string `json:"schedule"`
	Pass      bool   `json:"pass"`
	Invariant string `json:"invariant,omitempty"`
	Op        int    `json:"op,omitempty"`
	TraceLine int    `json:"trace_line,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

type listVerdictsResult struct {
	Verdicts []verdictLine `json:"verdicts"`
}

type readStoreFileArgs struct {
	Path string `json:"path"`
}

type readStoreFileResult struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// healSession holds the deterministic state shared by the heal agent's
// tools and telemetry callbacks for one cycle.
type healSession struct {
	cfg         healConfig
	failingPath []string
	failing     map[string]bool

	mu           sync.Mutex
	modelSeq     int
	toolCalls    int
	pending      *modelPending
	patchAttempt int
	tried        map[string]bool
}

type modelPending struct {
	rec  attemptRecord
	text string
}

func (s *healSession) nextModelSeq() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.modelSeq++
	return s.modelSeq
}

func (s *healSession) currentTurn() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modelSeq
}

func (s *healSession) log(rec attemptRecord) {
	rec.Cycle = s.cfg.Cycle
	rec.Branch = s.cfg.Branch
	if err := appendAttempt(s.cfg.ResultsDir, rec); err != nil {
		fmt.Printf("[heal] warning: log attempt: %v\n", err)
	}
}

// afterModel is the ADK AfterModelCallback: logs intermediate tool-call
// responses immediately and keeps the final text response pending until
// its cascade outcome is known.
func (s *healSession) afterModel(resp *model.LLMResponse, respErr error) {
	seq := s.nextModelSeq()
	base := attemptRecord{
		AttemptID: fmt.Sprintf("heal-g%d-m%d", s.cfg.Cycle, seq),
		Kind:      "heal",
		Turn:      seq,
		Model:     "auto",
	}
	if respErr != nil {
		base.Error = respErr.Error()
		s.log(base)
		fmt.Printf("[heal] %s ERROR: %s\n", base.AttemptID, respErr.Error())
		return
	}
	rec := fillModelRecord(base, resp)

	if len(rec.ToolNames) > 0 {
		s.log(rec)
		fmt.Printf("[heal] %s model=%s latency=%.1fs tokens=%d/%d -> tool calls: %s\n",
			rec.AttemptID, rec.ModelServed, float64(rec.LatencyMs)/1000, rec.PromptTokens, rec.CompTokens, strings.Join(rec.ToolNames, ", "))
		return
	}

	text := ""
	if resp.Content != nil {
		var parts []string
		for _, p := range resp.Content.Parts {
			if p != nil && p.Text != "" {
				parts = append(parts, p.Text)
			}
		}
		text = strings.Join(parts, "\n")
	}
	s.mu.Lock()
	s.pending = &modelPending{rec: rec, text: text}
	s.mu.Unlock()
}

func fillModelRecord(rec attemptRecord, resp *model.LLMResponse) attemptRecord {
	rec.ModelServed = resp.ModelVersion
	if u := resp.UsageMetadata; u != nil {
		rec.PromptTokens = int(u.PromptTokenCount)
		rec.CompTokens = int(u.CandidatesTokenCount)
	}
	if resp.CustomMetadata != nil {
		if v, ok := resp.CustomMetadata["costUsd"].(float64); ok {
			rec.CostUSD = v
		}
		if v, ok := resp.CustomMetadata["latencyMs"].(int64); ok {
			rec.LatencyMs = v
		}
		if v, ok := resp.CustomMetadata["lengthRetry"].(bool); ok {
			rec.LengthRetry = v
		}
	}
	if resp.Content != nil {
		for _, p := range resp.Content.Parts {
			if p != nil && p.FunctionCall != nil {
				rec.ToolNames = append(rec.ToolNames, p.FunctionCall.Name)
			}
		}
	}
	return rec
}

func (s *healSession) takePending() *modelPending {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pending
	s.pending = nil
	return p
}

// --- tools ---

func (s *healSession) replayTool(_ agent.Context, in replayArgs) (replayResult, error) {
	start := time.Now()
	argsJSON, _ := json.Marshal(in)
	sched := filepath.Base(in.Schedule)
	var path string
	for _, p := range s.cfg.SuitePaths {
		if filepath.Base(p) == sched {
			path = p
			break
		}
	}
	if path == "" {
		msg := fmt.Sprintf("error: unknown schedule %q (available: %s)", sched, strings.Join(baseNames(s.cfg.SuitePaths), ", "))
		s.logTool("replay", string(argsJSON), msg, time.Since(start))
		return replayResult{Detail: msg}, nil
	}
	if s.failing != nil && !s.failing[sched] {
		msg := fmt.Sprintf("error: schedule %s already passes on the current store; replay only failing schedules. The cascade re-runs the full suite after every patch and reports regressions.", sched)
		s.logTool("replay", string(argsJSON), msg, time.Since(start))
		return replayResult{Schedule: sched, Detail: msg}, nil
	}
	results, err := s.cfg.Tools.RunSuite(s.cfg.StoreDir, []string{path})
	if err != nil {
		s.logTool("replay", string(argsJSON), "error: "+err.Error(), time.Since(start))
		return replayResult{}, err
	}
	if len(results) == 0 {
		return replayResult{}, fmt.Errorf("replay: no verdict returned")
	}
	r := results[0]
	out := replayResult{
		Schedule: r.Schedule, Pass: r.Pass, Invariant: r.Invariant,
		Op: r.Op, TraceLine: r.TraceLine, Detail: r.Detail, Prefix: r.Prefix,
		Trace: r.Trace, Truncated: r.Truncated,
	}
	raw, _ := json.Marshal(out)
	s.logTool("replay", string(argsJSON), string(raw), time.Since(start))
	return out, nil
}

func (s *healSession) listVerdictsTool(_ agent.Context, _ listVerdictsArgs) (listVerdictsResult, error) {
	start := time.Now()
	results, err := s.cfg.Tools.RunSuite(s.cfg.StoreDir, s.cfg.SuitePaths)
	if err != nil {
		s.logTool("list_verdicts", "{}", "error: "+err.Error(), time.Since(start))
		return listVerdictsResult{}, err
	}
	out := listVerdictsResult{}
	for _, r := range results {
		out.Verdicts = append(out.Verdicts, verdictLine{
			Schedule: r.Schedule, Pass: r.Pass, Invariant: r.Invariant,
			Op: r.Op, TraceLine: r.TraceLine, Detail: r.Detail,
		})
	}
	raw, _ := json.Marshal(out)
	s.logTool("list_verdicts", "{}", string(raw), time.Since(start))
	return out, nil
}

func (s *healSession) readStoreFileTool(_ agent.Context, in readStoreFileArgs) (readStoreFileResult, error) {
	start := time.Now()
	argsJSON, _ := json.Marshal(in)
	clean := filepath.Clean(strings.TrimPrefix(in.Path, "./"))
	clean = strings.TrimPrefix(clean, "store/")
	if clean == "" || strings.HasPrefix(clean, "..") || strings.Contains(clean, "/") {
		msg := fmt.Sprintf("error: invalid store file path %q", in.Path)
		s.logTool("read_store_file", string(argsJSON), msg, time.Since(start))
		return readStoreFileResult{Path: in.Path, Content: msg}, nil
	}
	raw, err := os.ReadFile(filepath.Join(s.cfg.StoreDir, clean))
	if err != nil {
		msg := "error: " + err.Error()
		s.logTool("read_store_file", string(argsJSON), msg, time.Since(start))
		return readStoreFileResult{Path: in.Path, Content: msg}, nil
	}
	content := truncate(string(raw), 12000)
	s.logTool("read_store_file", string(argsJSON), content, time.Since(start))
	return readStoreFileResult{Path: "store/" + clean, Content: content}, nil
}

func (s *healSession) readScheduleTool(_ agent.Context, in readScheduleArgs) (readScheduleResult, error) {
	start := time.Now()
	argsJSON, _ := json.Marshal(in)
	sched := filepath.Base(in.Schedule)
	var path string
	for _, p := range s.cfg.SuitePaths {
		if filepath.Base(p) == sched {
			path = p
			break
		}
	}
	if path == "" {
		msg := fmt.Sprintf("error: unknown schedule %q (available: %s)", sched, strings.Join(baseNames(s.cfg.SuitePaths), ", "))
		s.logTool("read_schedule", string(argsJSON), msg, time.Since(start))
		return readScheduleResult{Schedule: sched, Content: msg}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		msg := "error: " + err.Error()
		s.logTool("read_schedule", string(argsJSON), msg, time.Since(start))
		return readScheduleResult{Schedule: sched, Content: msg}, nil
	}
	content := compactJSON(raw)
	s.logTool("read_schedule", string(argsJSON), content, time.Since(start))
	return readScheduleResult{Schedule: sched, Content: content}, nil
}

func (s *healSession) logTool(name, args, result string, dur time.Duration) {
	s.mu.Lock()
	s.toolCalls++
	n := s.toolCalls
	s.mu.Unlock()
	rec := attemptRecord{
		AttemptID:  fmt.Sprintf("tool-g%d-%d", s.cfg.Cycle, n),
		Kind:       "tool",
		Cycle:      s.cfg.Cycle,
		Branch:     s.cfg.Branch,
		Turn:       s.currentTurn(),
		ToolName:   name,
		ToolArgs:   truncate(args, 200),
		ToolResult: truncate(result, 1200),
		ToolMs:     dur.Milliseconds(),
	}
	if err := appendAttempt(s.cfg.ResultsDir, rec); err != nil {
		fmt.Printf("[heal] warning: log tool: %v\n", err)
	}
	fmt.Printf("[heal]   tool %s %s (%dms)\n", name, truncate(args, 80), dur.Milliseconds())
}

// budgetNote reports how many model calls this patch attempt has used.
// The harness appends it to every tool response so the agent can pace
// exploration and propose a patch before the cap.
func (s *healSession) budgetNote() string {
	n := s.currentTurn()
	max := s.cfg.MaxModelCalls
	if max <= 0 {
		max = 1
	}
	switch {
	case n >= max-1:
		return fmt.Sprintf("budget: %d/%d model calls used - last call before the cap: reply with your edit blocks now", n, max)
	case n > max/2:
		return fmt.Sprintf("budget: %d/%d model calls used - start converging; propose your patch in your next reply", n, max)
	default:
		return fmt.Sprintf("budget: %d/%d model calls used - tools run freely; keep exploring while you need evidence", n, max)
	}
}

// runHeal runs the single bounded-turn heal agent for one cycle using an
// ADK LlmAgent (framework-managed tool loop) inside an outer patch loop.
func runHeal(ctx context.Context, cfg healConfig) (healOutcome, error) {
	outcome := healOutcome{Failed: append([]failedNote(nil), cfg.Failed...)}

	invSet := map[string]bool{}
	for _, f := range cfg.Failures {
		if f.Invariant != "" {
			invSet[f.Invariant] = true
		}
	}
	invList := make([]string, 0, len(invSet))
	for inv := range invSet {
		invList = append(invList, inv)
	}
	sort.Strings(invList)

	hs := &healSession{cfg: cfg, tried: map[string]bool{}, failing: map[string]bool{}}
	for _, f := range cfg.Failures {
		hs.failingPath = append(hs.failingPath, filepath.Join(cfg.SuiteDir, f.Schedule))
		hs.failing[filepath.Base(f.Schedule)] = true
	}

	m := newNexusModel("auto", cfg.Client)

	replayTool, err := functiontool.New(functiontool.Config{
		Name:        "replay",
		Description: "Run one FAILING schedule against the current store and return its verdict (and the failing trace prefix). Do not replay passing schedules; the cascade re-runs the full suite after every patch.",
	}, hs.replayTool)
	if err != nil {
		return outcome, err
	}
	listTool, err := functiontool.New(functiontool.Config{
		Name:        "list_verdicts",
		Description: "Return the verdicts of the whole current train suite for the current store.",
	}, hs.listVerdictsTool)
	if err != nil {
		return outcome, err
	}
	readTool, err := functiontool.New(functiontool.Config{
		Name:        "read_store_file",
		Description: "Read one file under store/ (e.g. store/step.go).",
	}, hs.readStoreFileTool)
	if err != nil {
		return outcome, err
	}
	readSchedTool, err := functiontool.New(functiontool.Config{
		Name:        "read_schedule",
		Description: "Read the JSON of one schedule in the current train suite (client ops and faults).",
	}, hs.readScheduleTool)
	if err != nil {
		return outcome, err
	}

	genCfg := &genai.GenerateContentConfig{MaxOutputTokens: int32(cfg.MaxTokens)}
	if cfg.Temperature >= 0 {
		t := float32(cfg.Temperature)
		genCfg.Temperature = &t
	}

	ag, err := llmagent.New(llmagent.Config{
		Name:        "heal_agent",
		Description: "Repairs the replicated key-value store so all invariants and the liveness floor hold.",
		Model:       m,
		InstructionProvider: func(agent.ReadonlyContext) (string, error) {
			return healSystemPrompt(), nil
		},
		Tools:                 []tool.Tool{replayTool, listTool, readTool, readSchedTool},
		GenerateContentConfig: genCfg,
		AfterModelCallbacks: []llmagent.AfterModelCallback{
			func(_ agent.Context, resp *model.LLMResponse, respErr error) (*model.LLMResponse, error) {
				hs.afterModel(resp, respErr)
				if respErr != nil {
					return nil, respErr
				}
				return resp, nil
			},
		},
		AfterToolCallbacks: []llmagent.AfterToolCallback{
			func(_ agent.Context, _ tool.Tool, _, result map[string]any, err error) (map[string]any, error) {
				if err == nil && result != nil {
					result["budget"] = hs.budgetNote()
				}
				return result, err
			},
		},
	})
	if err != nil {
		return outcome, err
	}

	r, err := runner.New(runner.Config{
		AppName:           "kintsugi",
		Agent:             ag,
		SessionService:    session.InMemoryService(),
		AutoCreateSession: true,
	})
	if err != nil {
		return outcome, err
	}
	userID := "kintsugi"
	sessionID := fmt.Sprintf("heal-g%d", cfg.Cycle)

	initial, err := healUserPrompt(healInput{
		StoreDir:      cfg.StoreDir,
		SuiteDir:      cfg.SuiteDir,
		Branch:        cfg.Branch,
		Cycle:         cfg.Cycle,
		Failures:      cfg.Failures,
		Accepted:      cfg.Accepted,
		Failed:        cfg.Failed,
		PrevPassed:    cfg.PrevPassed,
		Total:         cfg.Total,
		ForceRewrite:  cfg.ForceRewrite,
		Refactor:      cfg.Refactor,
		QualityBefore: quality.Score(cfg.StoreDir),
	})
	if err != nil {
		return outcome, err
	}

	feedback := initial
	patchAttempts := 0
	if cfg.Refactor {
		outcome.RefactorAttempt = true
	}
	for patchAttempts < cfg.MaxPatches {
		patchAttempts++
		hs.mu.Lock()
		hs.pending = nil
		hs.mu.Unlock()

		var runErr error
		runCfg := agent.RunConfig{MaxLLMCalls: cfg.MaxModelCalls}
		for _, err := range r.Run(ctx, userID, sessionID, genai.NewContentFromText(feedback, "user"), runCfg) {
			if err != nil {
				runErr = err
				break
			}
		}
		if runErr != nil {
			return outcome, fmt.Errorf("heal agent run: %w", runErr)
		}
		pending := hs.takePending()
		if pending == nil {
			return outcome, fmt.Errorf("heal agent produced no text response")
		}
		rec := pending.rec
		rec.ClassIDs = invList
		rec.SuitePassed = cfg.PrevPassed
		rec.SuiteTotal = cfg.Total

		patch, perr := tools.ParsePatch(pending.text)
		if perr != nil {
			rec.Patch = pending.text
			rec.Rejection = "patch_parse"
			rec.Detail = perr.Error()
			hs.log(rec)
			fmt.Printf("[heal] %s model=%s patch parse error: %s\n", rec.AttemptID, rec.ModelServed, perr.Error())
			outcome.LastRejection = rec.Rejection
			outcome.LastDetail = rec.Detail
			outcome.Failed = append(outcome.Failed, failedNote{
				Summary: fmt.Sprintf("unparseable patch (turn %d)", rec.Turn),
				Reason:  "patch_parse: " + perr.Error(),
			})
			feedback = fmt.Sprintf("PATCH PARSE ERROR: %s. The reply was not evaluated; this consumed patch attempt %d/%d.\nFormat, exactly: a line `FILE: store/<name>.go`, then a block `<<<<<<< SEARCH` / exact old lines / `=======` / new lines / `>>>>>>> REPLACE` - or `<<<<<<< FULL` / whole file / `>>>>>>> END`.\nReply with edit blocks only.", perr.Error(), patchAttempts, cfg.MaxPatches)
			continue
		}

		rec.Patch = pending.text
		patchHash := patch.Hash()
		rec.DiffHash = patchHash
		rec.ChangedFiles = patch.ChangedFiles()
		if hs.tried[patchHash] {
			rec.Rejection = "duplicate_patch"
			rec.Detail = fmt.Sprintf("patch %s was already rejected in this cycle", patchHash)
			hs.log(rec)
			fmt.Printf("[heal] %s model=%s patch=%s -> REJECTED (duplicate_patch)\n", rec.AttemptID, rec.ModelServed, patchHash)
			outcome.LastRejection = rec.Rejection
			outcome.LastDetail = rec.Detail
			outcome.Failed = append(outcome.Failed, failedNote{
				Summary: fmt.Sprintf("duplicate patch %s", patchHash),
				Reason:  rec.Detail,
			})
			feedback = fmt.Sprintf("PATCH REJECTED (duplicate_patch): patch %s was already tried and rejected in this cycle. An identical resubmission is rejected without evaluation. Change the mechanism, not the wording. The store is unchanged. Reply with edit blocks.", patchHash)
			continue
		}
		hs.tried[patchHash] = true

		var out tools.Outcome
		var err error
		if cfg.Refactor {
			out, err = cfg.Tools.CascadeRefactor(cfg.StoreDir, cfg.SuitePaths, patch)
		} else {
			out, err = cfg.Tools.Cascade(cfg.StoreDir, cfg.SuitePaths, hs.failingPath, patch)
		}
		if err != nil {
			rec.Error = err.Error()
			hs.log(rec)
			return outcome, fmt.Errorf("cascade: %w", err)
		}
		rec.ApplyOK = out.ApplyOK
		rec.CompileOK = out.CompileOK
		rec.ApplyMs = out.ApplyMs
		rec.BuildMs = out.BuildMs
		rec.VerifyMs = out.VerifyMs
		rec.SuitePassed = out.SuitePassed
		rec.SuiteTotal = out.SuiteTotal
		rec.Detail = out.Detail

		if cfg.Refactor {
			rejection := out.RejectionReason
			accepted := out.BehaviorIdentical && rejection == ""
			rec.Rejection = rejection
			rec.Detail = out.Detail
			rec.Accepted = accepted
			hs.log(rec)
			if accepted {
				fmt.Printf("[heal] %s model=%s patch=%s quality %d->%d behavior=identical -> ACCEPTED (refactor)\n",
					rec.AttemptID, rec.ModelServed, patch.Hash(), out.QualityBefore, out.QualityAfter)
				outcome.Accepted = true
				outcome.Patch = patch
				outcome.Outcome = out
				outcome.AcceptedNote = &acceptedNote{
					AttemptID: rec.AttemptID,
					Invariant: "refactor",
					Summary:   fmt.Sprintf("quality %d -> %d, behavior identical (patch %s)", out.QualityBefore, out.QualityAfter, patch.Hash()),
				}
				outcome.PatchAttempts = patchAttempts
				outcome.ToolCalls = hs.toolCalls
				return outcome, nil
			}
			fmt.Printf("[heal] %s model=%s patch=%s -> REJECTED (%s: %s)\n",
				rec.AttemptID, rec.ModelServed, patch.Hash(), rejection, truncateDetail(out.Detail))
			outcome.LastRejection = rejection
			outcome.LastDetail = out.Detail
			outcome.Failed = append(outcome.Failed, failedNote{
				Summary: fmt.Sprintf("refactor patch %s", patch.Hash()),
				Reason:  rejection + ": " + out.Detail,
			})
			feedback = formatRefactorFeedback(out, rejection, out.Detail, patchHash, patchAttempts, cfg.MaxPatches)
			continue
		}

		regressionOK := true
		rejection := out.RejectionReason
		detail := out.Detail
		var regressed, stillFailing []verdictLine
		if out.CompileOK && len(out.Results) > 0 {
			passSet := map[string]bool{}
			for _, r := range out.Results {
				passSet[r.Schedule] = r.Pass
				if !r.Pass {
					vl := verdictLine{
						Schedule: r.Schedule, Pass: false, Invariant: r.Invariant,
						Op: r.Op, TraceLine: r.TraceLine, Detail: r.Detail,
					}
					if cfg.PrevPassing[r.Schedule] {
						regressed = append(regressed, vl)
					} else {
						stillFailing = append(stillFailing, vl)
					}
				}
			}
			names := make([]string, 0, len(cfg.PrevPassing))
			for name := range cfg.PrevPassing {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				if pass, ok := passSet[name]; !ok || !pass {
					regressionOK = false
					rejection = "regression"
					detail = fmt.Sprintf("previously passing schedule %s now fails", name)
					break
				}
			}
			if regressionOK && out.SuitePassed <= cfg.PrevPassed {
				rejection = "no_improvement"
				detail = fmt.Sprintf("suite still %d/%d passing", out.SuitePassed, out.SuiteTotal)
			}
		}
		accepted := out.ApplyOK && out.CompileOK && regressionOK && rejection == "" && out.SuitePassed > cfg.PrevPassed
		rec.RegressionOK = regressionOK
		rec.Rejection = rejection
		rec.Detail = detail
		rec.Accepted = accepted
		hs.log(rec)
		if accepted {
			fmt.Printf("[heal] %s model=%s latency=%.1fs patch=%s apply=ok build=ok suite=%d/%d regression=ok -> ACCEPTED\n",
				rec.AttemptID, rec.ModelServed, float64(rec.LatencyMs)/1000, patch.Hash(), out.SuitePassed, out.SuiteTotal)
			outcome.Accepted = true
			outcome.Patch = patch
			outcome.Outcome = out
			outcome.AcceptedNote = &acceptedNote{
				AttemptID: rec.AttemptID,
				Invariant: strings.Join(invList, ","),
				Summary:   fmt.Sprintf("changed %s (patch %s)", strings.Join(patch.ChangedFiles(), ", "), patch.Hash()),
			}
			outcome.PatchAttempts = patchAttempts
			outcome.ToolCalls = hs.toolCalls
			return outcome, nil
		}

		fmt.Printf("[heal] %s model=%s latency=%.1fs patch=%s apply=%v build=%v suite=%d/%d regression=%v -> REJECTED (%s: %s)\n",
			rec.AttemptID, rec.ModelServed, float64(rec.LatencyMs)/1000, patch.Hash(), out.ApplyOK, out.CompileOK, out.SuitePassed, out.SuiteTotal, regressionOK, rejection, truncateDetail(detail))
		outcome.LastRejection = rejection
		outcome.LastDetail = detail
		outcome.Failed = append(outcome.Failed, failedNote{
			Summary: fmt.Sprintf("patch %s changing %s", patch.Hash(), strings.Join(patch.ChangedFiles(), ",")),
			Reason:  rejection + ": " + detail,
		})
		feedback = formatOutcomeFeedback(out, rejection, detail, patchHash, regressed, stillFailing, patchAttempts, cfg.MaxPatches, cfg.PrevPassed, cfg.Total)
	}

	outcome.PatchAttempts = patchAttempts
	outcome.ToolCalls = hs.toolCalls
	return outcome, nil
}

func truncateDetail(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

func baseNames(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		out = append(out, filepath.Base(p))
	}
	return out
}
