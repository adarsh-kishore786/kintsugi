package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// attemptRecord is one row of agents/results/attempts.jsonl: one model
// call, one candidate patch or one attack proposal, fully logged.
type attemptRecord struct {
	AttemptID    string   `json:"attemptId"`
	Kind         string   `json:"kind"` // heal | attack
	TS           string   `json:"ts"`
	Generation   int      `json:"generation"`
	Slot         int      `json:"slot,omitempty"`
	ClassID      string   `json:"classId,omitempty"`
	Invariant    string   `json:"invariant,omitempty"`
	Target       string   `json:"targetSchedule,omitempty"`
	RetryRound   int      `json:"retryRound,omitempty"`
	Mode         string   `json:"mode,omitempty"`
	Model        string   `json:"modelRequested"`
	ModelServed  string   `json:"modelServed,omitempty"`
	PromptTokens int      `json:"promptTokens,omitempty"`
	CompTokens   int      `json:"completionTokens,omitempty"`
	CostUSD      float64  `json:"costUsd,omitempty"`
	LatencyMs    int64    `json:"latencyMs,omitempty"`
	ApplyMs      int64    `json:"applyMs,omitempty"`
	BuildMs      int64    `json:"buildMs,omitempty"`
	VerifyMs     int64    `json:"verifyMs,omitempty"`
	Patch        string   `json:"patch,omitempty"`
	DiffHash     string   `json:"diffHash,omitempty"`
	ChangedFiles []string `json:"changedFiles,omitempty"`
	Commit       string   `json:"commit,omitempty"`
	Hypothesis   string   `json:"hypothesis,omitempty"`
	ScheduleFile string   `json:"scheduleFile,omitempty"`
	ScheduleJSON string   `json:"scheduleJson,omitempty"`
	ApplyOK      bool     `json:"applyOk"`
	CompileOK    bool     `json:"compileOk"`
	TargetPass   bool     `json:"targetPass,omitempty"`
	SuitePassed  int      `json:"suitePassed"`
	SuiteTotal   int      `json:"suiteTotal"`
	RegressionOK bool     `json:"regressionOk"`
	Accepted     bool     `json:"accepted"`
	Violation    bool     `json:"violation,omitempty"`
	Rejection    string   `json:"rejectionReason,omitempty"`
	Detail       string   `json:"detail,omitempty"`
	Error        string   `json:"error,omitempty"`
}

func appendAttempt(resultsDir string, rec attemptRecord) error {
	if err := os.MkdirAll(resultsDir, 0o755); err != nil {
		return err
	}
	if rec.TS == "" {
		rec.TS = time.Now().UTC().Format(time.RFC3339)
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	path := filepath.Join(resultsDir, "attempts.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return err
	}
	return nil
}
