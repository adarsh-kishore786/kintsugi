package verify_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func TestRunStubFailsLiveness(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}

	got, err := verify.Run(schedule)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if len(got.Trace) != 2 {
		t.Fatalf("got %d trace entries, want 2: %+v", len(got.Trace), got.Trace)
	}
	if got.Truncated {
		t.Fatal("Run unexpectedly reported truncation")
	}
	if got.Verdict.Pass || got.Verdict.Invariant != "liveness-floor" || got.Verdict.Op != 1 {
		t.Fatalf("verdict = %+v, want liveness-floor op 1", got.Verdict)
	}
}
