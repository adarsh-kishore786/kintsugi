package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

type restartStepper struct {
	events []store.Event
}

func (r *restartStepper) Step(ev store.Event) []store.Effect {
	r.events = append(r.events, ev)
	switch ev := ev.(type) {
	case store.RestartEvent:
		return []store.Effect{store.Recover{
			Node:  ev.Node,
			State: map[string]any{"entries": []any{}},
		}}
	case store.PutEvent:
		return []store.Effect{store.Ack{Node: ev.Node, Op: ev.Op}}
	default:
		return nil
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

	var stepper *restartStepper
	trace := sim.NewWithStepper(schedule, func() sim.Stepper {
		stepper = &restartStepper{}
		return stepper
	}).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return &restartStepper{} }, trace)

	want := strings.Join([]string{
		`{"at":1,"kind":"crash","node":0}`,
		`{"at":2,"kind":"reject","node":0,"op":1,"reason":"node crashed"}`,
		`{"at":3,"kind":"restart","node":0}`,
		`{"at":3,"kind":"recover","node":0,"state":{"entries":[]}}`,
		`{"at":4,"kind":"ack","node":0,"op":2}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)

	if len(stepper.events) != 2 {
		t.Fatalf("store got %d events, want 2 (restart and post-restart op): %+v", len(stepper.events), stepper.events)
	}
	if ev, ok := stepper.events[0].(store.RestartEvent); !ok || ev.Node != 0 {
		t.Fatalf("first store event = %+v, want restart for node 0", stepper.events[0])
	}
	if ev, ok := stepper.events[1].(store.PutEvent); !ok || ev.Op != 2 {
		t.Fatalf("second store event = %+v, want put op 2", stepper.events[1])
	}
}
