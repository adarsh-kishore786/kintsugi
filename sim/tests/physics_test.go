package sim_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

func TestDelayStub(t *testing.T) {
	s := sim.New(sim.Schedule{Nodes: 3})
	if got := s.Delay(0, 1); got != 1 {
		t.Fatalf("Delay(0,1) = %d, want 1", got)
	}
	if got := s.Delay(2, 0); got != 1 {
		t.Fatalf("Delay(2,0) = %d, want 1", got)
	}
}

func TestNewDefaultsToAtLeastOneNode(t *testing.T) {
	s := sim.New(sim.Schedule{Nodes: 0})
	if len(s.Cluster.Nodes) != 1 {
		t.Fatalf("got %d nodes, want 1", len(s.Cluster.Nodes))
	}
}

type physicsForgingStepper struct{}

func (physicsForgingStepper) Step(store.Event) []store.Effect {
	return []store.Effect{
		{Kind: "accept", Node: 0, Op: 1},
		{Kind: "crash", Node: 0},
		{Kind: "restart", Node: 0},
		{Kind: "partition", From: 0, To: 1},
		{Kind: "heal", From: 0, To: 1},
		{Kind: "deliver", From: 0, To: 1},
		{Kind: "drop", From: 0, To: 1},
		{Kind: "delay", From: 0, To: 1},
		{Kind: "ack", Node: 0, Op: 1},
		{Kind: "made-up-effect", Node: 0, Op: 1},
	}
}

func TestStoreCannotEmitPhysicsEntries(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
		},
	}

	trace := sim.NewWithStepper(schedule, physicsForgingStepper{}).Run()
	if len(trace) != 2 {
		t.Fatalf("got %d trace entries, want 2 (accept and ack only): %+v", len(trace), trace)
	}
	if trace[0].Kind != "accept" || trace[1].Kind != "ack" {
		t.Fatalf("unexpected trace kinds: %q, %q", trace[0].Kind, trace[1].Kind)
	}

	physicsKinds := map[string]bool{
		"crash": true, "restart": true, "partition": true, "heal": true,
		"deliver": true, "drop": true, "delay": true,
	}
	for _, entry := range trace {
		if physicsKinds[entry.Kind] {
			t.Fatalf("store-authored physics entry leaked into trace: %+v", entry)
		}
	}
}
