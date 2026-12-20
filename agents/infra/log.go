package infra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// attemptRecord is one row of agents/results/attempts.jsonl: one model
// call (heal turn or attack attempt) or one deterministic tool call.
// Every field is optional so a single struct covers all kinds.
type attemptRecord struct {
	AttemptID    string   `json:"attemptId"`
	Kind         string   `json:"kind"` // heal | attack | tool
	TS           string   `json:"ts"`
	Cycle        int      `json:"cycle,omitempty"`
	Branch       string   `json:"branch,omitempty"`
	Turn         int      `json:"turn,omitempty"`
	Mode         string   `json:"mode,omitempty"`
	Cell         string   `json:"cell,omitempty"`
	Invariant    string   `json:"invariant,omitempty"`
	ClassIDs     []string `json:"classIds,omitempty"`
	Target       string   `json:"targetSchedule,omitempty"`
	Model        string   `json:"modelRequested,omitempty"`
	ModelServed  string   `json:"modelServed,omitempty"`
	PromptTokens int      `json:"promptTokens,omitempty"`
	CompTokens   int      `json:"completionTokens,omitempty"`
	CostUSD      float64  `json:"costUsd,omitempty"`
	LatencyMs    int64    `json:"latencyMs,omitempty"`
	ToolName     string   `json:"toolName,omitempty"`
	ToolArgs     string   `json:"toolArgs,omitempty"`
	ToolResult   string   `json:"toolResult,omitempty"`
	ToolMs       int64    `json:"toolMs,omitempty"`
	Patch        string   `json:"patch,omitempty"`
	DiffHash     string   `json:"diffHash,omitempty"`
	ChangedFiles []string `json:"changedFiles,omitempty"`
	ToolNames    []string `json:"toolCallsRequested,omitempty"`
	Hypothesis   string   `json:"hypothesis,omitempty"`
	ScheduleFile string   `json:"scheduleFile,omitempty"`
	ScheduleJSON string   `json:"scheduleJson,omitempty"`
	ApplyOK      bool     `json:"applyOk"`
	CompileOK    bool     `json:"compileOk"`
	ApplyMs      int64    `json:"applyMs,omitempty"`
	BuildMs      int64    `json:"buildMs,omitempty"`
	VerifyMs     int64    `json:"verifyMs,omitempty"`
	SuitePassed  int      `json:"suitePassed"`
	SuiteTotal   int      `json:"suiteTotal"`
	RegressionOK bool     `json:"regressionOk"`
	Accepted     bool     `json:"accepted"`
	Violation    bool     `json:"violation,omitempty"`
	LengthRetry  bool     `json:"lengthRetry,omitempty"`
	Rejection    string   `json:"rejectionReason,omitempty"`
	Detail       string   `json:"detail,omitempty"`
	Error        string   `json:"error,omitempty"`
	Commit       string   `json:"commit,omitempty"`
}

// cycleRecord is one row of agents/results/cycles.jsonl: the summary of
// one generation cycle (the growth-curve data).
type cycleRecord struct {
	Cycle           int     `json:"cycle"`
	Branch          string  `json:"branch"`
	Base            string  `json:"base"`
	TS              string  `json:"ts"`
	PassedBefore    int     `json:"passedBefore"`
	Total           int     `json:"total"`
	Failures        int     `json:"failures"`
	AttackAdmitted  int     `json:"attackAdmitted"`
	HealAccepted    bool    `json:"healAccepted"`
	PassedAfter     int     `json:"passedAfter"`
	PatchAttempts   int     `json:"patchAttempts"`
	ToolCalls       int     `json:"toolCalls"`
	DiffHash        string  `json:"diffHash,omitempty"`
	Commit          string  `json:"commit,omitempty"`
	HeldoutPassed   int     `json:"heldoutPassed,omitempty"`
	HeldoutTotal    int     `json:"heldoutTotal,omitempty"`
	Refactor        bool    `json:"refactor,omitempty"`
	MsgsPerWrite    float64 `json:"msgsPerWrite,omitempty"`
	TicksToCommit   int64   `json:"ticksToCommitP95,omitempty"`
	TicksToReadP95  int64   `json:"ticksToReadP95,omitempty"`
	ThroughputAtSla float64 `json:"throughputAtSla,omitempty"`
	RecoveryTicks   int64   `json:"recoveryTicksP95,omitempty"`
	DurableAmp      float64 `json:"durableAmp,omitempty"`
	ReadAmp         float64 `json:"readAmp,omitempty"`
	Detail          string  `json:"detail,omitempty"`
}

func appendJSONLine(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(raw, '\n'))
	return err
}

func appendAttempt(resultsDir string, rec attemptRecord) error {
	if rec.TS == "" {
		rec.TS = time.Now().UTC().Format(time.RFC3339)
	}
	return appendJSONLine(filepath.Join(resultsDir, "attempts.jsonl"), rec)
}

func appendCycle(resultsDir string, rec cycleRecord) error {
	if rec.TS == "" {
		rec.TS = time.Now().UTC().Format(time.RFC3339)
	}
	return appendJSONLine(filepath.Join(resultsDir, "cycles.jsonl"), rec)
}
