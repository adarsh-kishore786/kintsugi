package sim_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

type countingStepper struct {
	calls int
}

func (c *countingStepper) Step(store.Event) []store.Effect {
	c.calls++
	return []store.Effect{{Kind: "ack", Node: 0, Op: 1}}
}

func TestOpToCrashedNodeIsRejectedWithoutCallingStore(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 1, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 2, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
		},
	}

	stepper := &countingStepper{}
	trace := sim.NewWithStepper(schedule, stepper).Run()

	if stepper.calls != 0 {
		t.Fatalf("store Step called %d times for a crashed node, want 0", stepper.calls)
	}
	if len(trace) != 2 {
		t.Fatalf("got %d trace entries, want 2: %+v", len(trace), trace)
	}
	if trace[0].Kind != "crash" || trace[0].Node == nil || *trace[0].Node != 0 {
		t.Fatalf("unexpected crash entry: %+v", trace[0])
	}
	if trace[1].Kind != "reject" || trace[1].Node == nil || *trace[1].Node != 0 || trace[1].Op == nil || *trace[1].Op != 1 || trace[1].Reason != "node crashed" {
		t.Fatalf("unexpected reject entry: %+v", trace[1])
	}
}
