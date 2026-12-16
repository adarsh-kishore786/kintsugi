package sim_test

import (
	"math/rand"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

func TestDelayUsesSeededJitter(t *testing.T) {
	const seed int64 = 42
	a := sim.New(sim.Schedule{Seed: seed, Nodes: 3})
	b := sim.New(sim.Schedule{Seed: seed, Nodes: 3})
	ref := rand.New(rand.NewSource(seed))
	seen := make(map[int64]bool)

	for i := 0; i < 20; i++ {
		got := a.Delay(0, 1)
		if other := b.Delay(0, 1); got != other {
			t.Fatalf("draw %d: same-seed delay %d != %d", i, got, other)
		}
		want := int64(2) + ref.Int63n(2)
		if got != want {
			t.Fatalf("draw %d: delay %d, want %d", i, got, want)
		}
		seen[got] = true
	}
	if len(seen) < 2 {
		t.Fatal("jitter never varied across 20 draws")
	}
}

func TestDelayDifferentSeedsDiffer(t *testing.T) {
	a := sim.New(sim.Schedule{Seed: 1, Nodes: 3})
	b := sim.New(sim.Schedule{Seed: 2, Nodes: 3})

	allSame := true
	for i := 0; i < 20; i++ {
		if a.Delay(0, 1) != b.Delay(0, 1) {
			allSame = false
			break
		}
	}
	if allSame {
		t.Fatal("different seeds produced identical delay streams")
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
