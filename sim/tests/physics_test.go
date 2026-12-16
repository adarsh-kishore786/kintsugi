package sim_test

import (
	"math/rand"
	"strings"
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

type linkLatencyStepper struct{}

func (linkLatencyStepper) Step(ev store.Event) []store.Effect {
	if ev.Kind == "put" {
		return []store.Effect{{
			Kind: "send",
			From: ev.Node,
			To:   2,
			Msg:  map[string]any{"type": "link", "op": ev.Op},
		}}
	}
	return nil
}

func TestPerLinkBaseLatency(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 1}},
		},
	}

	trace := sim.NewWithStepper(schedule, linkLatencyStepper{}).Run()
	checkSemantics(t, schedule, func() sim.Stepper { return linkLatencyStepper{} }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"send","from":1,"to":2,"msg":{"type":"link","op":1}}`,
		`{"at":3,"kind":"deliver","from":1,"to":2}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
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
	checkSemantics(t, schedule, func() sim.Stepper { return physicsForgingStepper{} }, trace)

	want := strings.Join([]string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		"",
	}, "\n")
	assertTraceJSONL(t, trace, want)
}
