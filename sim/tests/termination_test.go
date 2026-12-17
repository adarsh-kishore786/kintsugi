package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

type infiniteStepper struct {
	calls int
}

func (i *infiniteStepper) Step(ev store.Event) []store.Effect {
	i.calls++
	node, op := 0, 0
	switch ev := ev.(type) {
	case store.PutEvent:
		node, op = ev.Node, ev.Op
	case store.GetEvent:
		node, op = ev.Node, ev.Op
	case store.DeleteEvent:
		node, op = ev.Node, ev.Op
	case store.DeliverEvent:
		node, op = ev.Node, ev.Op
	case store.RestartEvent:
		node = ev.Node
	}
	to := (node + 1) % 3
	return []store.Effect{store.Send{
		From: node,
		To:   to,
		Msg:  map[string]any{"type": "loop", "op": op},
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

	var stepper *infiniteStepper
	s := sim.NewWithStepper(schedule, func() sim.Stepper {
		stepper = &infiniteStepper{}
		return stepper
	})
	s.MaxEvents = 3
	trace := s.Run()
	checkSemanticsWithLimit(t, schedule, func() sim.Stepper { return &infiniteStepper{} }, trace, 3)
	if !s.Truncated {
		t.Fatal("Run did not report truncation after hitting MaxEvents")
	}

	want := strings.Join([]string{
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"loop","op":1}}`,
		`{"at":2,"kind":"deliver","from":0,"to":1}`,
		`{"at":2,"kind":"send","from":1,"to":2,"msg":{"type":"loop","op":1}}`,
		`{"at":6,"kind":"deliver","from":1,"to":2}`,
		`{"at":6,"kind":"send","from":2,"to":0,"msg":{"type":"loop","op":1}}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)

	if stepper.calls != 3 {
		t.Fatalf("store Step called %d times, want 3", stepper.calls)
	}
}
