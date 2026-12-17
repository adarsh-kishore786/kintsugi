package sim_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestSemanticCheckerRejectsCorruptedTraces(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  42,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
		},
	}
	newStepper := func() sim.Stepper { return newContractStore(schedule.Nodes) }

	correct := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
	if diff := semanticTraceDiff(schedule, newStepper, correct, sim.MaxProcessedEvents); diff != "" {
		t.Fatalf("semantic checker rejected a correct trace: %s", diff)
	}

	cases := []struct {
		name   string
		mutate func(sim.Trace) sim.Trace
	}{
		{
			name: "wrong tick",
			mutate: func(tr sim.Trace) sim.Trace {
				e := tr[4].(sim.DeliverEntry)
				e.At = 999
				tr[4] = e
				return tr
			},
		},
		{
			name: "wrong node",
			mutate: func(tr sim.Trace) sim.Trace {
				e := tr[0].(sim.AcceptEntry)
				e.Node = 1
				tr[0] = e
				return tr
			},
		},
		{
			name: "wrong payload",
			mutate: func(tr sim.Trace) sim.Trace {
				e := tr[1].(sim.SendEntry)
				e.Msg = map[string]any{
					"type":  "replicate",
					"op":    1,
					"key":   "alpha",
					"value": "mutated",
				}
				tr[1] = e
				return tr
			},
		},
		{
			name: "swapped order",
			mutate: func(tr sim.Trace) sim.Trace {
				tr[4], tr[5] = tr[5], tr[4]
				return tr
			},
		},
		{
			name: "missing line",
			mutate: func(tr sim.Trace) sim.Trace {
				return append(tr[:4], tr[5:]...)
			},
		},
		{
			name: "extra line",
			mutate: func(tr sim.Trace) sim.Trace {
				return append(tr, sim.AckEntry{At: 99, Node: 0, Op: 1})
			},
		},
		{
			name: "wrong kind",
			mutate: func(tr sim.Trace) sim.Trace {
				e := tr[4].(sim.DeliverEntry)
				tr[4] = sim.DropEntry{At: e.At, From: e.From, To: e.To}
				return tr
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
			corrupted := tc.mutate(trace)
			if diff := semanticTraceDiff(schedule, newStepper, corrupted, sim.MaxProcessedEvents); diff == "" {
				t.Fatalf("semantic checker accepted corrupted trace (%s)", tc.name)
			}
		})
	}
}
