package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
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

	got, err := sim.Run(schedule).JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}
	want := strings.Join([]string{
		`{"at":0,"kind":"reject","node":0,"op":1,"reason":"refused"}`,
		`{"at":11,"kind":"crash","node":0}`,
		`{"at":15,"kind":"read","node":1,"op":4,"value":"","found":false}`,
		`{"at":20,"kind":"partition","a":0,"b":1}`,
		"",
	}, "\n")
	if string(got) != want {
		t.Fatalf("trace mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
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
	if len(trace) != 3 {
		t.Fatalf("got %d trace entries, want 3", len(trace))
	}
	wantKinds := []string{"crash", "restart", "partition"}
	for i, want := range wantKinds {
		if trace[i].Kind != want {
			t.Fatalf("entry %d kind = %q, want %q", i, trace[i].Kind, want)
		}
	}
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

	got, err := sim.Run(schedule).JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}
	want := strings.Join([]string{
		`{"at":1,"kind":"crash","node":0}`,
		`{"at":2,"kind":"restart","node":0}`,
		`{"at":3,"kind":"partition","a":1,"b":2}`,
		`{"at":4,"kind":"heal","a":1,"b":2}`,
		"",
	}, "\n")
	if string(got) != want {
		t.Fatalf("trace mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRepeatedRunResetsJitterState(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
		},
	}

	s := sim.NewWithStepper(schedule, newContractStore(schedule.Nodes))
	first, err := s.Run().JSONL()
	if err != nil {
		t.Fatalf("first JSONL returned error: %v", err)
	}
	second, err := s.Run().JSONL()
	if err != nil {
		t.Fatalf("second JSONL returned error: %v", err)
	}
	if string(first) != string(second) {
		t.Fatalf("repeated Run changed jittered trace\nfirst:\n%s\nsecond:\n%s", first, second)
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

	first, err := sim.Run(schedule).JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}
	for i := 0; i < 100; i++ {
		got, err := sim.Run(schedule).JSONL()
		if err != nil {
			t.Fatalf("run %d JSONL returned error: %v", i, err)
		}
		if string(got) != string(first) {
			t.Fatalf("run %d produced different trace\n got:\n%s\nwant:\n%s", i, got, first)
		}
	}
}
