package main

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestDDMinShrinksFailingSchedule(t *testing.T) {
	// Failing schedule (stub store) with irrelevant events.
	sched := sim.Schedule{Seed: 5, Nodes: 3, Events: []sim.Event{
		{At: 1, Op: &sim.Op{ID: 1, Client: 1, Kind: "get", Key: "k9", To: 0}},
		{At: 2, Op: &sim.Op{ID: 2, Client: 2, Kind: "put", Key: "k1", Value: "v1", To: 1}},
		{At: 4, Fault: &sim.Fault{Kind: "partition", A: 0, B: 1}},
		{At: 10, Op: &sim.Op{ID: 3, Client: 2, Kind: "get", Key: "k1", To: 1}},
		{At: 12, Fault: &sim.Fault{Kind: "heal", A: 0, B: 1}},
		{At: 20, Op: &sim.Op{ID: 4, Client: 3, Kind: "put", Key: "k2", Value: "v2", To: 2}},
	}}
	min := ddminSchedule(sched, "liveness-floor")
	if len(min.Events) >= len(sched.Events) {
		t.Fatalf("ddmin did not shrink: %d -> %d", len(sched.Events), len(min.Events))
	}
	if len(min.Events) == 0 {
		t.Fatal("ddmin emptied the schedule")
	}
}
