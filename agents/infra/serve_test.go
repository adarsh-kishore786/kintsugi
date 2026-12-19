package infra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeStateAndPage(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Create(filepath.Join(dir, "attempts.jsonl"))
	rec, _ := json.Marshal(attemptRecord{AttemptID: "heal-g1-m1", Kind: "heal", TS: "2026-12-17T00:00:01Z", ModelServed: "m1", Accepted: true, LatencyMs: 5})
	_, _ = f.Write(append(rec, '\n'))
	f.Close()
	rec2, _ := json.Marshal(attemptRecord{AttemptID: "tool-g1-1", Kind: "tool", TS: "2026-12-17T00:00:02Z", ToolName: "replay"})
	if err := appendJSONLine(filepath.Join(dir, "attempts.jsonl"), json.RawMessage(rec2)); err != nil {
		t.Fatal(err)
	}
	if err := appendCycle(dir, cycleRecord{Cycle: 1, Branch: "kintsugi/gen-001", Base: "main", PassedBefore: 0, Total: 3, Failures: 3, HealAccepted: true, PassedAfter: 3}); err != nil {
		t.Fatal(err)
	}

	state, err := buildServeState(dir)
	if err != nil {
		t.Fatalf("buildServeState: %v", err)
	}
	if state.Summary.Cycles != 1 || state.Summary.AcceptedPatches != 1 || state.Summary.ToolCalls != 1 {
		t.Fatalf("summary = %+v", state.Summary)
	}
	if state.Summary.LatestSuite != "3/3" {
		t.Fatalf("latestSuite = %q", state.Summary.LatestSuite)
	}
	if len(state.Attempts) != 2 || state.Attempts[0].AttemptID != "tool-g1-1" {
		t.Fatalf("feed order wrong: %+v", state.Attempts)
	}
	if len(state.Routing) != 1 || state.Routing[0].Model != "m1" {
		t.Fatalf("routing = %+v", state.Routing)
	}

	if len(dashboardHTML) < 1000 || !strings.Contains(dashboardHTML, "Kintsugi") {
		t.Fatal("dashboard html missing")
	}
}
