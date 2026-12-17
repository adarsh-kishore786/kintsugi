package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/store"
)

type allEffectsStepper struct{}

func (allEffectsStepper) Step(ev store.Event) []store.Effect {
	if _, ok := ev.(store.PutEvent); !ok {
		return nil
	}
	return []store.Effect{
		store.Accept{Node: 0, Op: 1},
		store.Reject{Node: 1, Op: 2, Reason: "refused"},
		store.Send{From: 0, To: 1, Msg: map[string]any{"type": "ping", "op": 1}},
		store.Confirm{From: 1, To: 0, Op: 1},
		store.Ack{Node: 0, Op: 1},
		store.Read{Node: 2, Op: 3, Value: "v", Found: true},
		store.ClaimCoordination{Node: 0, Epoch: 4},
		store.Ballot{From: 1, To: 0, Epoch: 4, Granted: true},
		store.DurableWrite{Node: 0, Sequence: 5, Epoch: 4},
		store.Recover{Node: 0, State: map[string]any{"entries": []any{}}},
	}
}

func TestAllStoreEffectsConvertToTypedEntries(t *testing.T) {
	schedule := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
		},
	}
	trace := sim.NewWithStepper(schedule, func() sim.Stepper { return allEffectsStepper{} }).Run()
	data, err := trace.JSONL()
	if err != nil {
		t.Fatalf("JSONL: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 10 {
		t.Fatalf("got %d trace lines, want at least 10:\n%s", len(lines), data)
	}
	want := []string{
		`{"at":0,"kind":"accept","node":0,"op":1}`,
		`{"at":0,"kind":"reject","node":1,"op":2,"reason":"refused"}`,
		`{"at":0,"kind":"send","from":0,"to":1,"msg":{"op":1,"type":"ping"}}`,
		`{"at":0,"kind":"confirm","op":1,"from":1,"to":0}`,
		`{"at":0,"kind":"ack","node":0,"op":1}`,
		`{"at":0,"kind":"read","node":2,"op":3,"value":"v","found":true}`,
		`{"at":0,"kind":"claim-coordination","node":0,"epoch":4}`,
		`{"at":0,"kind":"ballot","from":1,"to":0,"epoch":4,"granted":true}`,
		`{"at":0,"kind":"durable-write","node":0,"epoch":4,"sequence":5}`,
		`{"at":0,"kind":"recover","node":0,"state":{"entries":[]}}`,
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d = %s, want %s", i, lines[i], w)
		}
	}

	if got := sim.EntryKind(trace[0]); got != "accept" {
		t.Errorf("EntryKind = %q, want accept", got)
	}
	if op, ok := sim.EntryOp(trace[0]); !ok || op != 1 {
		t.Errorf("EntryOp = (%d,%v), want (1,true)", op, ok)
	}
	if node, ok := sim.EntryNode(trace[0]); !ok || node != 0 {
		t.Errorf("EntryNode = (%d,%v), want (0,true)", node, ok)
	}
}
