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

	correct := sim.NewWithStepper(schedule, newContractStore(schedule.Nodes)).Run()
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
				tr[4].At = 999
				return tr
			},
		},
		{
			name: "wrong node",
			mutate: func(tr sim.Trace) sim.Trace {
				tr[0].Node = intPtr(1)
				return tr
			},
		},
		{
			name: "wrong payload",
			mutate: func(tr sim.Trace) sim.Trace {
				tr[1].Msg = map[string]any{
					"type":  "replicate",
					"op":    1,
					"key":   "alpha",
					"value": "mutated",
				}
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
				return append(tr, sim.Entry{At: 99, Kind: "ack", Node: intPtr(0), Op: intPtr(1)})
			},
		},
		{
			name: "wrong kind",
			mutate: func(tr sim.Trace) sim.Trace {
				tr[4].Kind = "drop"
				return tr
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			trace := sim.NewWithStepper(schedule, newContractStore(schedule.Nodes)).Run()
			corrupted := tc.mutate(trace)
			if diff := semanticTraceDiff(schedule, newStepper, corrupted, sim.MaxProcessedEvents); diff == "" {
				t.Fatalf("semantic checker accepted corrupted trace (%s)", tc.name)
			}
		})
	}
}
