package sim_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestDelayFaultDelaysInFlightMessage(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 1, Fault: &sim.Fault{Kind: "delay", A: 0, B: 1, Ticks: 2}},
		},
	}

	trace := sim.NewWithStepper(schedule, newContractStore(schedule.Nodes)).Run()

	var delayed, deliveredTo1, deliveredTo2 bool
	for _, e := range trace {
		switch e.Kind {
		case "delay":
			if e.From == nil || *e.From != 0 || e.To == nil || *e.To != 1 || e.Ticks == nil || *e.Ticks != 2 {
				t.Fatalf("unexpected delay entry: %+v", e)
			}
			delayed = true
		case "deliver":
			if e.To != nil && *e.To == 1 {
				if e.At != 5 {
					t.Fatalf("delivery to node 1 at %d, want 5", e.At)
				}
				deliveredTo1 = true
			}
			if e.To != nil && *e.To == 2 {
				if e.At != 3 {
					t.Fatalf("delivery to node 2 at %d, want 3", e.At)
				}
				deliveredTo2 = true
			}
		}
	}
	if !delayed || !deliveredTo1 || !deliveredTo2 {
		t.Fatalf("missing expected entries: delayed=%v deliveredTo1=%v deliveredTo2=%v\ntrace:\n%+v", delayed, deliveredTo1, deliveredTo2, trace)
	}
}

func TestReorderFaultReversesInFlightDeliveryOrder(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "1", To: 0}},
			{At: 1, Op: &sim.Op{ID: 2, Client: 1, Kind: "put", Key: "beta", Value: "2", To: 0}},
			{At: 2, Fault: &sim.Fault{Kind: "reorder", A: 0, B: 1}},
		},
	}

	trace := sim.NewWithStepper(schedule, newContractStore(schedule.Nodes)).Run()

	var confirmOps []int
	for _, e := range trace {
		if e.Kind == "confirm" && e.From != nil && *e.From == 1 && e.To != nil && *e.To == 0 && e.Op != nil {
			confirmOps = append(confirmOps, *e.Op)
		}
	}
	if len(confirmOps) != 2 {
		t.Fatalf("got confirm ops %v, want 2 confirmations", confirmOps)
	}
	if confirmOps[0] != 2 || confirmOps[1] != 1 {
		t.Fatalf("confirm order = %v, want [2 1] after reorder", confirmOps)
	}
}

func TestDuplicateFaultDuplicatesInFlightMessage(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 1, Fault: &sim.Fault{Kind: "duplicate", A: 0, B: 1}},
		},
	}

	trace := sim.NewWithStepper(schedule, newContractStore(schedule.Nodes)).Run()

	deliveredTo := map[int]int{}
	for _, e := range trace {
		if e.Kind == "deliver" && e.To != nil {
			deliveredTo[*e.To]++
		}
	}
	if deliveredTo[1] != 2 || deliveredTo[2] != 1 {
		t.Fatalf("deliveries = %v, want node 1 twice and node 2 once\ntrace:\n%+v", deliveredTo, trace)
	}
}

func TestDropFaultDropsInFlightMessage(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 1, Fault: &sim.Fault{Kind: "drop", A: 0, B: 1}},
		},
	}

	trace := sim.NewWithStepper(schedule, newContractStore(schedule.Nodes)).Run()

	var dropped, deliveredTo1, deliveredTo2 bool
	for _, e := range trace {
		switch e.Kind {
		case "drop":
			if e.From == nil || *e.From != 0 || e.To == nil || *e.To != 1 {
				t.Fatalf("unexpected drop entry: %+v", e)
			}
			dropped = true
		case "deliver":
			if e.To != nil && *e.To == 1 {
				deliveredTo1 = true
			}
			if e.To != nil && *e.To == 2 {
				deliveredTo2 = true
			}
		}
	}
	if !dropped || deliveredTo1 || !deliveredTo2 {
		t.Fatalf("unexpected trace: dropped=%v deliveredTo1=%v deliveredTo2=%v\ntrace:\n%+v", dropped, deliveredTo1, deliveredTo2, trace)
	}
}
