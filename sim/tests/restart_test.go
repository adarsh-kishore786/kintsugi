package sim_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

type restartStepper struct {
	events []store.Event
}

func (r *restartStepper) Step(ev store.Event) []store.Effect {
	r.events = append(r.events, ev)
	switch ev.Kind {
	case "restart":
		return []store.Effect{{
			Kind:  "recover",
			Node:  ev.Node,
			State: map[string]any{"entries": []any{}},
		}}
	default:
		return []store.Effect{{Kind: "ack", Node: ev.Node, Op: ev.Op}}
	}
}

func TestRestartReachesStoreAndCrashedNodeDoesNot(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 1, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 2, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 3, Fault: &sim.Fault{Kind: "restart", Node: 0}},
			{At: 4, Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "beta", Value: "3", To: 0}},
		},
	}

	stepper := &restartStepper{}
	trace := sim.NewWithStepper(schedule, stepper).Run()

	if len(stepper.events) != 2 {
		t.Fatalf("store got %d events, want 2 (restart and post-restart op): %+v", len(stepper.events), stepper.events)
	}
	if stepper.events[0].Kind != "restart" || stepper.events[0].Node != 0 {
		t.Fatalf("first store event = %+v, want restart for node 0", stepper.events[0])
	}
	if stepper.events[1].Kind != "put" || stepper.events[1].Op != 2 {
		t.Fatalf("second store event = %+v, want put op 2", stepper.events[1])
	}

	wantKinds := []string{"crash", "reject", "restart", "recover", "ack"}
	if len(trace) != len(wantKinds) {
		t.Fatalf("got %d trace entries, want %d: %+v", len(trace), len(wantKinds), trace)
	}
	for i, want := range wantKinds {
		if trace[i].Kind != want {
			t.Fatalf("entry %d kind = %q, want %q: %+v", i, trace[i].Kind, want, trace)
		}
	}
	if trace[3].Node == nil || *trace[3].Node != 0 {
		t.Fatalf("recover entry missing node 0: %+v", trace[3])
	}
}
