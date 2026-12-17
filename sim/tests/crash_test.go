package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

type countingStepper struct {
	calls int
}

func (c *countingStepper) Step(store.Event) []store.Effect {
	c.calls++
	return []store.Effect{store.Ack{Node: 0, Op: 1}}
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

	var stepper *countingStepper
	trace := sim.NewWithStepper(schedule, func() sim.Stepper {
		stepper = &countingStepper{}
		return stepper
	}).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return &countingStepper{} }, trace)

	want := strings.Join([]string{
		`{"at":1,"kind":"crash","node":0}`,
		`{"at":2,"kind":"reject","node":0,"op":1,"reason":"node crashed"}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
	if stepper.calls != 0 {
		t.Fatalf("store Step called %d times for a crashed node, want 0", stepper.calls)
	}
}
