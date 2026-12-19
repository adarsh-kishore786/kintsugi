package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/agents/tools"
	"github.com/adarsh-kishore786/kintsugi/sim"
)

func metricSchedule(t *testing.T, faults ...string) string {
	t.Helper()
	evs := []sim.Event{
		{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k1", Value: "v1", To: 0}},
		{At: 20, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k1", To: 0}},
	}
	for i, f := range faults {
		evs = append(evs, sim.Event{At: int64(5 + i), Fault: &sim.Fault{Kind: f, Node: 0, A: 0, B: 1}})
	}
	raw, err := json.Marshal(sim.Schedule{Seed: 1, Nodes: 3, Events: evs})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func writeJSONL(t *testing.T, path string, rows []any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var out []byte
	for _, r := range rows {
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, raw...)
		out = append(out, '\n')
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestMetricsSyntheticLogs(t *testing.T) {
	root := t.TempDir()
	resultsDir := filepath.Join(root, "agents", "results")
	schedPlain := metricSchedule(t)
	schedFault := metricSchedule(t, "crash", "restart")

	attempts := []any{
		// cycle 1: admitted + near-miss + invalid
		attemptRecord{AttemptID: "attack-g1-1", Kind: "attack", Cycle: 1, Mode: "hypothesis", Invariant: "liveness-floor",
			Hypothesis: "stub rejects writes", ScheduleJSON: schedPlain, ScheduleFile: "h1.json", Accepted: true, Violation: true, CostUSD: 0.01},
		attemptRecord{AttemptID: "attack-g1-2", Kind: "attack", Cycle: 1, Mode: "mutation", Invariant: "liveness-floor",
			Hypothesis: "stub rejects writes", ScheduleJSON: schedPlain, Rejection: "no_violation", CostUSD: 0.01},
		attemptRecord{AttemptID: "attack-g1-3", Kind: "attack", Cycle: 1, Mode: "swarm", Rejection: "invalid_schedule", CostUSD: 0.005},
		// cycle 2: admitted + duplicate + undiscriminating
		attemptRecord{AttemptID: "attack-g2-1", Kind: "attack", Cycle: 2, Mode: "hypothesis", Invariant: "durable-write-survive-restart",
			Hypothesis: "crash loses state", ScheduleJSON: schedFault, ScheduleFile: "h2.json", Accepted: true, Violation: true, CostUSD: 0.02},
		attemptRecord{AttemptID: "attack-g2-2", Kind: "attack", Cycle: 2, Mode: "mutation", Invariant: "durable-write-survive-restart",
			Hypothesis: "crash loses state again", ScheduleJSON: schedFault, Error: "admit: duplicate schedule abc", CostUSD: 0.01},
		attemptRecord{AttemptID: "attack-g2-3", Kind: "attack", Cycle: 2, Mode: "swarm", Invariant: "durable-write-survive-restart",
			Hypothesis: "another crash scenario", ScheduleJSON: schedFault, Rejection: "undiscriminating", CostUSD: 0.01},
		// heal rows
		attemptRecord{AttemptID: "heal-g1-m1", Kind: "heal", Cycle: 1, Turn: 1, CostUSD: 0.01},
		attemptRecord{AttemptID: "heal-g1-m2", Kind: "heal", Cycle: 1, Turn: 2, CostUSD: 0.01},
		attemptRecord{AttemptID: "heal-g1-m3", Kind: "heal", Cycle: 1, Turn: 3, Patch: "FILE: store/step.go", Accepted: true, CostUSD: 0.01},
		attemptRecord{AttemptID: "heal-g2-m1", Kind: "heal", Cycle: 2, Turn: 1, Patch: "FILE: store/step.go", Rejection: "quality_gate", CostUSD: 0.01},
		attemptRecord{AttemptID: "heal-g2-m2", Kind: "heal", Cycle: 2, Turn: 2, Patch: "FILE: store/step.go", Accepted: true, CostUSD: 0.01},
	}
	cycles := []any{
		cycleRecord{Cycle: 1, Branch: "kintsugi/gen-001", Failures: 3, PassedBefore: 0, PassedAfter: 2, Total: 3,
			HealAccepted: true, PatchAttempts: 1, ToolCalls: 2, HeldoutPassed: 2, HeldoutTotal: 3, MsgsPerWrite: 0.5, TicksToCommit: 100},
		cycleRecord{Cycle: 2, Branch: "kintsugi/gen-002", Failures: 2, PassedBefore: 2, PassedAfter: 3, Total: 3,
			HealAccepted: true, PatchAttempts: 2, ToolCalls: 1, HeldoutPassed: 2, HeldoutTotal: 3, MsgsPerWrite: 0.4, TicksToCommit: 90},
	}
	writeJSONL(t, filepath.Join(resultsDir, "attempts.jsonl"), attempts)
	writeJSONL(t, filepath.Join(resultsDir, "cycles.jsonl"), cycles)

	m, err := computeMetrics(root, resultsDir, filepath.Join(root, "suites", "train"), "", false)
	if err != nil {
		t.Fatalf("computeMetrics: %v", err)
	}

	a := m.Attack
	if a.ModelCalls != 6 || a.ValidProposals != 5 || a.Admitted != 2 {
		t.Fatalf("attack counts: calls=%d proposals=%d admitted=%d", a.ModelCalls, a.ValidProposals, a.Admitted)
	}
	if !near(a.SuccessRate, 0.4) || !near(a.SuccessRatePerCall, 2.0/6.0) {
		t.Fatalf("attack success rates: %v %v", a.SuccessRate, a.SuccessRatePerCall)
	}
	wantOutcomes := map[string]int{"admitted": 2, "near_miss": 1, "invalid": 1, "duplicate": 1, "undiscriminating": 1}
	for k, v := range wantOutcomes {
		if a.Outcomes[k] != v {
			t.Errorf("outcome %s = %d, want %d (all: %v)", k, a.Outcomes[k], v, a.Outcomes)
		}
	}
	if !near(a.DuplicateRate, 0.2) || !near(a.NearMissRate, 0.2) {
		t.Errorf("rates: dup=%v near=%v", a.DuplicateRate, a.NearMissRate)
	}
	if a.UniqueInvariants != 2 || a.UniqueFailureClasses != 2 || !near(a.InvariantCoverage, 2.0/6.0) {
		t.Errorf("classes: inv=%d cells=%d coverage=%v", a.UniqueInvariants, a.UniqueFailureClasses, a.InvariantCoverage)
	}
	if !near(a.NovelClassRate, 1.0) {
		t.Errorf("novel class rate = %v, want 1.0", a.NovelClassRate)
	}
	if len(a.PerCycle) != 2 {
		t.Fatalf("per-cycle len = %d", len(a.PerCycle))
	}
	// cycle 1: identical hypotheses -> distance 0; cycle 2: distinct -> > 0.
	if a.PerCycle[0].HypothesisJaccard != 0 {
		t.Errorf("cycle 1 hypothesis distance = %v, want 0", a.PerCycle[0].HypothesisJaccard)
	}
	if a.PerCycle[1].HypothesisJaccard <= 0 {
		t.Errorf("cycle 2 hypothesis distance = %v, want > 0", a.PerCycle[1].HypothesisJaccard)
	}
	if a.PerCycle[0].UniqueFaultKinds != 0 || a.PerCycle[1].UniqueFaultKinds != 2 {
		t.Errorf("fault kinds per cycle: %d %d", a.PerCycle[0].UniqueFaultKinds, a.PerCycle[1].UniqueFaultKinds)
	}
	if a.AcrossLoop.MeanHypothesisJaccard <= 0 {
		t.Errorf("across-loop distance = %v, want > 0", a.AcrossLoop.MeanHypothesisJaccard)
	}

	h := m.Heal
	if h.HealCycles != 2 || h.AcceptedCycles != 2 || !near(h.SuccessRate, 1.0) {
		t.Errorf("heal: cycles=%d accepted=%d rate=%v", h.HealCycles, h.AcceptedCycles, h.SuccessRate)
	}
	if !near(h.PlausibleAt1, 0.5) {
		t.Errorf("plausible@1 = %v, want 0.5", h.PlausibleAt1)
	}
	if !near(h.TurnsMean, 2.5) || !near(h.TurnsMedian, 2.5) {
		t.Errorf("turns mean/median = %v / %v, want 2.5", h.TurnsMean, h.TurnsMedian)
	}
	if h.Rejections["quality_gate"] != 1 {
		t.Errorf("rejections = %v", h.Rejections)
	}
	if m.Mitigation.InCycleFailures != 5 || m.Mitigation.InCycleHealed != 3 || !near(m.Mitigation.InCycleHealRate, 0.6) {
		t.Errorf("in-cycle mitigation: %d/%d rate=%v", m.Mitigation.InCycleHealed, m.Mitigation.InCycleFailures, m.Mitigation.InCycleHealRate)
	}
	if m.Mitigation.Evaluated || m.Mitigation.AdmittedSchedules != 2 {
		t.Errorf("mitigation should be unevaluated with 2 admitted: %+v", m.Mitigation)
	}

	if m.Growth.Cycles != 2 || m.Growth.Accepted != 2 || m.Growth.GrowthPoints != 3 || m.Growth.TotalFailures != 5 {
		t.Errorf("growth: %+v", m.Growth)
	}
	if m.Heldout.Generations != 2 || !near(m.Heldout.LastPassRate, 2.0/3.0) || m.Heldout.RegressionEvents != 0 {
		t.Errorf("heldout: %+v", m.Heldout)
	}
	if !near(m.Heldout.MeanDeltaPP, 50.0/3.0) || !near(m.Heldout.MaxDeltaPP, 100.0/3.0) || !near(m.Heldout.MinDeltaPP, 0) {
		t.Errorf("heldout deltas: %+v", m.Heldout)
	}
	e := m.Efficiency
	if e.ModelCalls != 11 || e.TotalPatchProposals != 3 {
		t.Errorf("efficiency calls=%d patches=%d", e.ModelCalls, e.TotalPatchProposals)
	}
	if !near(e.LastMsgsPerWrite, 0.4) || e.LastTicksToCommitP95 != 90 {
		t.Errorf("efficiency last: msgs=%v ticks=%d", e.LastMsgsPerWrite, e.LastTicksToCommitP95)
	}
	if e.CostUSD <= 0 || e.CostPerAdmittedAttack <= 0 || e.CostPerAcceptedHeal <= 0 {
		t.Errorf("cost metrics: %+v", e)
	}
}

func TestMetricsMitigationEvaluatesFinalStore(t *testing.T) {
	root := setupTempRepo(t)
	resultsDir := filepath.Join(root, "agents", "results")
	suiteDir := filepath.Join(root, "suites", "train")

	// Admit one schedule file (copy of seed-001) into the suite and log it
	// as an admitted attack.
	seed, err := os.ReadFile(filepath.Join(suiteDir, "seed-001.json"))
	if err != nil {
		t.Fatal(err)
	}
	admittedName := "abc123.json"
	if err := os.WriteFile(filepath.Join(suiteDir, admittedName), seed, 0o644); err != nil {
		t.Fatal(err)
	}
	schedJSON := string(seed)
	writeJSONL(t, filepath.Join(resultsDir, "attempts.jsonl"), []any{
		attemptRecord{AttemptID: "attack-g1-1", Kind: "attack", Cycle: 1, Mode: "hypothesis", Invariant: "liveness-floor",
			Hypothesis: "stub rejects writes", ScheduleJSON: schedJSON, ScheduleFile: admittedName, Accepted: true, Violation: true},
		attemptRecord{AttemptID: "heal-g1-m1", Kind: "heal", Cycle: 1, Turn: 1, Patch: "FILE: store/step.go", Accepted: true},
	})
	writeJSONL(t, filepath.Join(resultsDir, "cycles.jsonl"), []any{
		cycleRecord{Cycle: 1, Branch: "kintsugi/gen-001", Failures: 3, PassedBefore: 0, PassedAfter: 3, Total: 3, HealAccepted: true, PatchAttempts: 1},
	})

	// Stub store fails everything -> 0/1 mitigated.
	m, err := computeMetrics(root, resultsDir, suiteDir, filepath.Join(root, "store"), true)
	if err != nil {
		t.Fatalf("computeMetrics: %v", err)
	}
	if !m.Mitigation.Evaluated || m.Mitigation.AdmittedSchedules != 1 || m.Mitigation.Mitigated != 0 {
		t.Fatalf("stub mitigation: %+v", m.Mitigation)
	}
	if len(m.Mitigation.StillFailing) != 1 {
		t.Fatalf("still failing: %v", m.Mitigation.StillFailing)
	}

	// Apply the shared-map store patch -> the admitted schedule passes.
	patch, err := tools.ParsePatch(testSharedMapPatch)
	if err != nil {
		t.Fatalf("parse patch: %v", err)
	}
	if _, err := patch.ApplyToDir(root); err != nil {
		t.Fatalf("apply patch: %v", err)
	}
	m2, err := computeMetrics(root, resultsDir, suiteDir, filepath.Join(root, "store"), true)
	if err != nil {
		t.Fatalf("computeMetrics (fixed store): %v", err)
	}
	if !m2.Mitigation.Evaluated || m2.Mitigation.Mitigated != 1 || !near(m2.Mitigation.MitigationRate, 1.0) {
		t.Fatalf("fixed-store mitigation: %+v", m2.Mitigation)
	}
}

func TestScheduleDescriptorAndJaccard(t *testing.T) {
	sched := metricSchedule(t, "crash", "restart")
	cell, hash, fks := scheduleDescriptor("liveness-floor", sched)
	if cell != "liveness-floor|crash+restart|get+put" {
		t.Errorf("cell = %q", cell)
	}
	if hash == "" || len(fks) != 2 {
		t.Errorf("hash=%q fks=%v", hash, fks)
	}
	if got := jaccardDistance(wordSet("alpha beta"), wordSet("alpha beta")); got != 0 {
		t.Errorf("identical distance = %v", got)
	}
	if got := jaccardDistance(wordSet("alpha beta"), wordSet("gamma delta")); !near(got, 1) {
		t.Errorf("disjoint distance = %v", got)
	}
	if got := jaccardDistance(wordSet("alpha beta"), wordSet("alpha gamma")); !near(got, 2.0/3.0) {
		t.Errorf("partial distance = %v", got)
	}
}
