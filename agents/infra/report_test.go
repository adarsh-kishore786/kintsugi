package infra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportGeneratesRoutingAndGrowth(t *testing.T) {
	dir := t.TempDir()
	attempts := []attemptRecord{
		{AttemptID: "heal-g1-m1", Kind: "heal", ModelServed: "model-a", PromptTokens: 10, CompTokens: 20, CostUSD: 0.001, LatencyMs: 100, Accepted: true},
		{AttemptID: "heal-g1-m2", Kind: "heal", ModelServed: "model-b", PromptTokens: 10, CompTokens: 5, CostUSD: 0.0005, LatencyMs: 200},
		{AttemptID: "attack-g1-1-r0", Kind: "attack", ModelServed: "model-a", PromptTokens: 5, CompTokens: 5, CostUSD: 0.0002, LatencyMs: 50, Violation: true},
		{AttemptID: "tool-g1-1", Kind: "tool", ToolName: "replay", ToolMs: 5},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "attempts.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range attempts {
		raw, _ := json.Marshal(a)
		_, _ = f.Write(append(raw, '\n'))
	}
	f.Close()

	if err := appendCycle(dir, cycleRecord{Cycle: 1, Branch: "kintsugi/gen-001", Base: "main", PassedBefore: 0, Total: 3, Failures: 3, HealAccepted: true, PassedAfter: 3, Commit: "abc1234"}); err != nil {
		t.Fatal(err)
	}

	if err := runReport([]string{"-results", dir}); err != nil {
		t.Fatalf("runReport: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rep reportData
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Cycles) != 1 || len(rep.Routing) != 2 {
		t.Fatalf("report data: cycles=%d routing=%d", len(rep.Cycles), len(rep.Routing))
	}
	if rep.TotalCalls != 3 {
		t.Fatalf("total calls = %d, want 3", rep.TotalCalls)
	}
	htmlRaw, err := os.ReadFile(filepath.Join(dir, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(htmlRaw)
	for _, want := range []string{"model-a", "model-b", "kintsugi/gen-001"} {
		if !strings.Contains(html, want) {
			t.Errorf("report.html missing %q", want)
		}
	}
}
