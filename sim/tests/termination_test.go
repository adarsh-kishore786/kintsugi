package sim_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

type infiniteStepper struct {
	calls int
}

func (i *infiniteStepper) Step(ev store.Event) []store.Effect {
	i.calls++
	to := (ev.Node + 1) % 3
	return []store.Effect{{
		Kind: "send",
		From: ev.Node,
		To:   to,
		Msg:  map[string]any{"type": "loop", "op": ev.Op},
	}}
}

func TestRunTerminatesOnEndlessMessageLoop(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
		},
	}

	stepper := &infiniteStepper{}
	trace := sim.NewWithStepper(schedule, stepper).Run()

	if stepper.calls != sim.MaxProcessedEvents {
		t.Fatalf("store Step called %d times, want %d", stepper.calls, sim.MaxProcessedEvents)
	}
	if len(trace) == 0 {
		t.Fatal("trace is empty; expected the run to process events before terminating")
	}
}
