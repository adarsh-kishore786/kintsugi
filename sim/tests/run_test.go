package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

func TestRunTrace(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 11, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 15, Op: &sim.Op{ID: 4, Client: 2, Kind: "get", Key: "alpha", To: 1}},
			{At: 20, Fault: &sim.Fault{Kind: "partition", A: 0, B: 1}},
		},
	}

	trace := sim.Run(schedule)
	checkSemantics(t, schedule, func() sim.Stepper { return store.New(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"reject","node":0,"op":1,"reason":"refused"}`,
		`{"at":11,"kind":"crash","node":0}`,
		`{"at":15,"kind":"read","node":1,"op":4,"value":"","found":false}`,
		`{"at":20,"kind":"partition","a":0,"b":1}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}

func TestRunOrdersSameTickByFileOrder(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 5, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 5, Fault: &sim.Fault{Kind: "restart", Node: 0}},
			{At: 5, Fault: &sim.Fault{Kind: "partition", A: 0, B: 1}},
		},
	}

	trace := sim.Run(schedule)
	checkSemantics(t, schedule, func() sim.Stepper { return store.New(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":5,"kind":"crash","node":0}`,
		`{"at":5,"kind":"restart","node":0}`,
		`{"at":5,"kind":"partition","a":0,"b":1}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}

func TestRunAllFaults(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  2,
		Nodes: 3,
		Events: []sim.Event{
			{At: 1, Fault: &sim.Fault{Kind: "crash", Node: 0}},
			{At: 2, Fault: &sim.Fault{Kind: "restart", Node: 0}},
			{At: 3, Fault: &sim.Fault{Kind: "partition", A: 1, B: 2}},
			{At: 4, Fault: &sim.Fault{Kind: "heal", A: 1, B: 2}},
		},
	}

	trace := sim.Run(schedule)
	checkSemantics(t, schedule, func() sim.Stepper { return store.New(schedule.Nodes) }, trace)

	want := strings.Join([]string{
		`{"at":1,"kind":"crash","node":0}`,
		`{"at":2,"kind":"restart","node":0}`,
		`{"at":3,"kind":"partition","a":1,"b":2}`,
		`{"at":4,"kind":"heal","a":1,"b":2}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}

func TestRepeatedRunResetsJitterState(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
		},
	}

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"send","from":0,"to":2,"msg":{"type":"replicate","op":1,"key":"alpha","value":"2"}}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":1}`,
		`{"at":3,"kind":"confirm","from":1,"to":0,"op":1}`,
		`{"at":3,"kind":"deliver","from":0,"to":2}`,
		`{"at":3,"kind":"confirm","from":2,"to":0,"op":1}`,
		"",
	}, "\n")

	s := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) })
	first := s.Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, first)
	assertTraceJSONL(t, first, want)
	second := s.Run()
	checkSemantics(t, schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }, second)
	assertTraceJSONL(t, second, want)
}

type statefulStepper struct {
	count int
}

func (s *statefulStepper) Step(store.Event) []store.Effect {
	s.count++
	return []store.Effect{store.Ack{Node: 0, Op: s.count}}
}

func TestRunStartsFromCleanStepperState(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
		},
	}

	s := sim.NewWithStepper(schedule, func() sim.Stepper {
		return &statefulStepper{}
	})
	want := strings.Join([]string{
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		"",
	}, "\n")

	first := s.Run()
	assertTraceJSONL(t, first, want)
	second := s.Run()
	assertTraceJSONL(t, second, want)
}

func TestRunReportsTruncationAndResetsIt(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "a", Value: "1", To: 0}},
			{At: 1, Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "b", Value: "2", To: 0}},
		},
	}
	s := sim.New(schedule)
	s.MaxEvents = 1
	s.Run()
	if !s.Truncated {
		t.Fatal("Run did not report truncation when MaxEvents < queued events")
	}

	s.MaxEvents = 10
	s.Run()
	if s.Truncated {
		t.Fatal("Truncated was not reset on the next Run")
	}
}

func TestRunIsDeterministic(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  99,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
			{At: 2, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k", To: 1}},
			{At: 3, Op: &sim.Op{ID: 3, Client: 2, Kind: "delete", Key: "k", To: 2}},
			{At: 4, Fault: &sim.Fault{Kind: "crash", Node: 0}},
		},
	}

	want := strings.Join([]string{
		`{"at":0,"kind":"reject","node":0,"op":1,"reason":"refused"}`,
		`{"at":2,"kind":"read","node":1,"op":2,"value":"","found":false}`,
		`{"at":3,"kind":"reject","node":2,"op":3,"reason":"refused"}`,
		`{"at":4,"kind":"crash","node":0}`,
		"",
	}, "\n")

	first := sim.Run(schedule)
	checkSemantics(t, schedule, func() sim.Stepper { return store.New(schedule.Nodes) }, first)
	assertTraceJSONL(t, first, want)
	for i := 1; i < 100; i++ {
		assertTraceJSONL(t, sim.Run(schedule), want)
	}
}
