package sim_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestNoopPhysicsFaultsEmitNothingWhenNoMessagesInFlight(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Fault: &sim.Fault{Kind: "delay", A: 0, B: 1, Ticks: 2}},
			{At: 1, Fault: &sim.Fault{Kind: "drop", A: 0, B: 1}},
			{At: 2, Fault: &sim.Fault{Kind: "duplicate", A: 0, B: 1}},
			{At: 3, Fault: &sim.Fault{Kind: "reorder", A: 0, B: 1}},
		},
	}

	var stepper *countingStepper
	trace := sim.NewWithStepper(schedule, func() sim.Stepper {
		stepper = &countingStepper{}
		return stepper
	}).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return &countingStepper{} }, trace)

	assertTraceJSONL(t, trace, "")
	if stepper.calls != 0 {
		t.Fatalf("store Step called %d times, want 0", stepper.calls)
	}
}
