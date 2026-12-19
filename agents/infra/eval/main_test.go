package main

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func intPtr(v int) *int { return &v }

func TestScheduleMetricsRecoveryAndAmplification(t *testing.T) {
	sched := sim.Schedule{Seed: 7, Nodes: 3, Events: []sim.Event{
		{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "a", Value: "1", To: 0}},
		{At: 5, Op: &sim.Op{ID: 3, Client: 1, Kind: "get", Key: "a", To: 1}},
		{At: 20, Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "b", Value: "2", To: 1}},
	}}
	trace := verify.Trace{
		{At: 0, Kind: "send", From: intPtr(0), To: intPtr(1)},
		{At: 2, Kind: "ack", Node: intPtr(0), Op: intPtr(1)},
		{At: 3, Kind: "durable-write", Node: intPtr(0), Sequence: intPtr(1), Epoch: intPtr(1)},
		{At: 3, Kind: "durable-write", Node: intPtr(1), Sequence: intPtr(1), Epoch: intPtr(1)},
		{At: 8, Kind: "read", Node: intPtr(1), Op: intPtr(3)},
		{At: 10, Kind: "crash", Node: intPtr(0)},
		{At: 14, Kind: "restart", Node: intPtr(0)},
		{At: 15, Kind: "recover", Node: intPtr(0)},
		{At: 25, Kind: "crash", Node: intPtr(1)},
		{At: 30, Kind: "restart", Node: intPtr(1)},
		{At: 36, Kind: "ack", Node: intPtr(1), Op: intPtr(2)},
	}
	m := scheduleMetrics(sched, trace)
	if m.CommittedWrite != 2 || m.Sends != 1 || m.Reads != 1 {
		t.Fatalf("committed=%d sends=%d reads=%d", m.CommittedWrite, m.Sends, m.Reads)
	}
	if m.DurableWrites != 2 || m.DurableAmp != 1 {
		t.Fatalf("durableWrites=%d durableAmp=%v", m.DurableWrites, m.DurableAmp)
	}
	if m.TicksToCommit != 16 || m.TicksToRead != 3 {
		t.Fatalf("ticksToCommitP95=%d ticksToReadP95=%d", m.TicksToCommit, m.TicksToRead)
	}
	if m.RecoveryTicksMax != 6 || m.RecoveryTicksP95 != 6 {
		t.Fatalf("recovery max=%d p95=%d", m.RecoveryTicksMax, m.RecoveryTicksP95)
	}
}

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
