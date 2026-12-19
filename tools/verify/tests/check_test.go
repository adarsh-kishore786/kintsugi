package verify_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func intPtr(v int) *int          { return &v }
func int64Ptr(v int64) *int64    { return &v }
func stringPtr(v string) *string { return &v }
func boolPtr(v bool) *bool       { return &v }

func TestCheckPassingTrace(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	trace := verify.Trace{
		{At: 0, Kind: "accept", Node: intPtr(0), Op: intPtr(1)},
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 2, Kind: "read", Node: intPtr(1), Op: intPtr(2), Value: stringPtr("2"), Found: boolPtr(true)},
	}

	got := verify.Check(schedule, trace)
	if !got.Pass {
		t.Fatalf("passing trace rejected: %+v", got)
	}
}

func TestCheckNoLostAckedWriteInFaultWindow(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{Op: &sim.Op{ID: 2, Client: 2, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	trace := verify.Trace{
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 1, Kind: "crash", Node: intPtr(0)},
		{At: 2, Kind: "read", Node: intPtr(1), Op: intPtr(2), Value: stringPtr(""), Found: boolPtr(false)},
	}

	got := verify.Check(schedule, trace)
	if got.Pass || got.Invariant != "no-lost-acknowledged-write" {
		t.Fatalf("verdict = %+v, want no-lost-acknowledged-write", got)
	}
	if got.Op != 1 || got.TraceLine != 3 {
		t.Fatalf("op/line = %d/%d, want 1/3", got.Op, got.TraceLine)
	}
}

func TestCheckLivenessPrecedenceOnCleanRead(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{Op: &sim.Op{ID: 2, Client: 2, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	trace := verify.Trace{
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 1, Kind: "read", Node: intPtr(1), Op: intPtr(2), Value: stringPtr(""), Found: boolPtr(false)},
	}

	got := verify.Check(schedule, trace)
	if got.Pass || got.Invariant != "liveness-floor" {
		t.Fatalf("verdict = %+v, want liveness-floor precedence", got)
	}
	if got.Op != 2 || got.TraceLine != 2 {
		t.Fatalf("op/line = %d/%d, want 2/2", got.Op, got.TraceLine)
	}
}

func TestCheckLivenessUnackedPut(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
		},
	}
	trace := verify.Trace{
		{At: 0, Kind: "accept", Node: intPtr(0), Op: intPtr(1)},
	}

	got := verify.Check(schedule, trace)
	if got.Pass || got.Invariant != "liveness-floor" || got.Op != 1 {
		t.Fatalf("verdict = %+v, want liveness-floor op 1", got)
	}
}

func TestCheckLivenessCatchesPutWithNoTraceEntry(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
		},
	}

	got := verify.Check(schedule, verify.Trace{})
	if got.Pass || got.Invariant != "liveness-floor" || got.Op != 1 {
		t.Fatalf("verdict = %+v, want liveness-floor op 1", got)
	}
}

func TestCheckMonotonicReads(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "old", To: 0}},
			{Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "alpha", Value: "new", To: 0}},
			{Op: &sim.Op{ID: 3, Client: 1, Kind: "get", Key: "alpha", To: 0}},
			{Op: &sim.Op{ID: 4, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	trace := verify.Trace{
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 1, Kind: "ack", Node: intPtr(0), Op: intPtr(2)},
		{At: 2, Kind: "read", Node: intPtr(0), Op: intPtr(3), Value: stringPtr("new"), Found: boolPtr(true)},
		{At: 3, Kind: "crash", Node: intPtr(0)},
		{At: 4, Kind: "read", Node: intPtr(1), Op: intPtr(4), Value: stringPtr("old"), Found: boolPtr(true)},
	}

	got := verify.Check(schedule, trace)
	if got.Pass || got.TraceLine != 5 {
		t.Fatalf("verdict = %+v, want failure at line 5", got)
	}
}

func TestCheckCoordinationUniqueness(t *testing.T) {
	trace := verify.Trace{
		{At: 0, Kind: "claim-coordination", Node: intPtr(0), Epoch: intPtr(1)},
		{At: 1, Kind: "claim-coordination", Node: intPtr(1), Epoch: intPtr(1)},
	}
	got := verify.Check(sim.Schedule{}, trace)
	if got.Pass || got.Invariant != "coordination-uniqueness" || got.TraceLine != 2 {
		t.Fatalf("verdict = %+v, want coordination-uniqueness line 2", got)
	}
}

func TestCheckHistoryPrefixAgreement(t *testing.T) {
	trace := verify.Trace{
		{At: 0, Kind: "durable-write", Node: intPtr(0), Sequence: intPtr(1), Epoch: intPtr(1)},
		{At: 1, Kind: "durable-write", Node: intPtr(0), Sequence: intPtr(2), Epoch: intPtr(2)},
		{At: 2, Kind: "durable-write", Node: intPtr(1), Sequence: intPtr(1), Epoch: intPtr(9)},
		{At: 3, Kind: "durable-write", Node: intPtr(1), Sequence: intPtr(2), Epoch: intPtr(2)},
	}
	got := verify.Check(sim.Schedule{}, trace)
	if got.Pass || got.Invariant != "history-prefix-agreement" || got.TraceLine != 4 {
		t.Fatalf("verdict = %+v, want history-prefix-agreement line 4", got)
	}
}

func TestCheckDurableWriteSurviveRestart(t *testing.T) {
	trace := verify.Trace{
		{At: 0, Kind: "durable-write", Node: intPtr(0), Sequence: intPtr(1), Epoch: intPtr(1)},
		{At: 1, Kind: "crash", Node: intPtr(0)},
		{At: 2, Kind: "recover", Node: intPtr(0), State: map[string]any{"entries": []any{}}},
	}
	got := verify.Check(sim.Schedule{}, trace)
	if got.Pass || got.Invariant != "durable-write-survive-restart" || got.TraceLine != 3 {
		t.Fatalf("verdict = %+v, want durable-write-survive-restart line 3", got)
	}

	okTrace := verify.Trace{
		{At: 0, Kind: "durable-write", Node: intPtr(0), Sequence: intPtr(1), Epoch: intPtr(1)},
		{At: 1, Kind: "crash", Node: intPtr(0)},
		{At: 2, Kind: "recover", Node: intPtr(0), State: map[string]any{
			"entries": []any{map[string]any{"sequence": float64(1), "epoch": float64(1)}},
		}},
	}
	if got := verify.Check(sim.Schedule{}, okTrace); !got.Pass {
		t.Fatalf("valid recover rejected: %+v", got)
	}
}

func TestCheckConcurrentUnackedWriteReadNotDiffed(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "old", To: 0}},
			{At: 1, Op: &sim.Op{ID: 2, Client: 2, Kind: "put", Key: "alpha", Value: "new", To: 0}},
			{At: 2, Op: &sim.Op{ID: 3, Client: 2, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	trace := verify.Trace{
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 1, Kind: "accept", Node: intPtr(0), Op: intPtr(2)},
		{At: 2, Kind: "read", Node: intPtr(1), Op: intPtr(3), Value: stringPtr("old"), Found: boolPtr(true)},
		{At: 3, Kind: "ack", Node: intPtr(0), Op: intPtr(2)},
	}
	if got := verify.Check(schedule, trace); !got.Pass {
		t.Fatalf("concurrent read should not be diffed: %+v", got)
	}
}

func TestCheckLivenessSkipsFaultActiveWindow(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 10, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 11, Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "beta", Value: "3", To: 0}},
		},
	}
	trace := verify.Trace{
		{At: 0, Kind: "accept", Node: intPtr(0), Op: intPtr(1)},
		{At: 0, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 10, Kind: "crash", Node: intPtr(0)},
		{At: 11, Kind: "accept", Node: intPtr(0), Op: intPtr(2)},
	}
	if got := verify.Check(schedule, trace); !got.Pass {
		t.Fatalf("fault-active put should not fail liveness: %+v", got)
	}
}

func TestCheckDelayBoundaryDoesNotConvictInFlightWrite(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{At: 19, Op: &sim.Op{ID: 3, Client: 1, Kind: "put", Key: "alpha", Value: "v0", To: 0}},
			{At: 20, Fault: &sim.Fault{Kind: "delay", A: 0, B: 1, Ticks: 10}},
		},
	}
	trace := verify.Trace{
		{At: 19, Kind: "accept", Node: intPtr(0), Op: intPtr(3)},
		{At: 20, Kind: "delay", A: intPtr(0), B: intPtr(1), Ticks: int64Ptr(10)},
		{At: 61, Kind: "ack", Node: intPtr(0), Op: intPtr(3)},
	}

	got := verify.Check(schedule, trace)
	if !got.Pass {
		t.Fatalf("in-flight write across delay boundary should pass: %+v", got)
	}
}

func TestCheckDelayBoundaryStillCatchesNeverAckedWrite(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{At: 19, Op: &sim.Op{ID: 3, Client: 1, Kind: "put", Key: "alpha", Value: "v0", To: 0}},
			{At: 20, Fault: &sim.Fault{Kind: "delay", A: 0, B: 1, Ticks: 10}},
		},
	}
	trace := verify.Trace{
		{At: 19, Kind: "accept", Node: intPtr(0), Op: intPtr(3)},
		{At: 20, Kind: "delay", A: intPtr(0), B: intPtr(1), Ticks: int64Ptr(10)},
	}

	got := verify.Check(schedule, trace)
	if got.Pass || got.Invariant != "liveness-floor" || got.Op != 3 {
		t.Fatalf("verdict = %+v, want liveness-floor op 3", got)
	}
}

func TestCheckSafetyOutranksEarlierLiveness(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 5, Fault: &sim.Fault{Kind: "delay", A: 0, B: 1, Ticks: 2}},
		},
	}
	trace := verify.Trace{
		{At: 5, Kind: "delay", A: intPtr(0), B: intPtr(1), Ticks: int64Ptr(2)},
		{At: 6, Kind: "claim-coordination", Node: intPtr(0), Epoch: intPtr(1)},
		{At: 7, Kind: "claim-coordination", Node: intPtr(1), Epoch: intPtr(1)},
	}

	got := verify.Check(schedule, trace)
	if got.Pass || got.Invariant != "coordination-uniqueness" || got.TraceLine != 3 {
		t.Fatalf("verdict = %+v, want coordination-uniqueness line 3", got)
	}
}

func TestCheckLivenessUsesAcksFromFaultWindow(t *testing.T) {
	schedule := sim.Schedule{
		Events: []sim.Event{
			{At: 0, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 1, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 10, Fault: &sim.Fault{Kind: "restart", Node: 0}},
			{At: 20, Op: &sim.Op{ID: 2, Client: 2, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	trace := verify.Trace{
		{At: 0, Kind: "crash", Node: intPtr(0)},
		{At: 1, Kind: "accept", Node: intPtr(0), Op: intPtr(1)},
		{At: 1, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 10, Kind: "restart", Node: intPtr(0)},
		{At: 20, Kind: "read", Node: intPtr(1), Op: intPtr(2), Value: stringPtr(""), Found: boolPtr(false)},
	}
	got := verify.Check(schedule, trace)
	if got.Pass || got.Invariant != "liveness-floor" || got.Op != 2 || got.TraceLine != 5 {
		t.Fatalf("verdict = %+v, want liveness-floor op 2 line 5", got)
	}
}
