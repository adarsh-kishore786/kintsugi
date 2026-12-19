package fingerprint

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func TestAtomsDeterministicAndSorted(t *testing.T) {
	sched := sim.Schedule{
		Seed: 1, Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
			{At: 4, Fault: &sim.Fault{Kind: "crash", Node: 2}},
			{At: 12, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k", To: 0}},
		},
	}
	res, err := verify.Run(sched)
	if err != nil {
		t.Fatal(err)
	}
	atoms := Atoms(sched, res.Trace)
	if len(atoms) == 0 {
		t.Fatal("no atoms")
	}
	for i := 1; i < len(atoms); i++ {
		if atoms[i-1] > atoms[i] {
			t.Fatalf("atoms not sorted: %v", atoms)
		}
	}
	joined := strings.Join(atoms, ",")
	for _, want := range []string{"fault:crash", "trace:reject", "trace:read", "op:put:clean:reject", "op:get:faulted:miss"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing atom %q in %v", want, atoms)
		}
	}
	// Stable across calls.
	again := Atoms(sched, res.Trace)
	if strings.Join(again, ",") != joined {
		t.Fatalf("atoms not deterministic: %v vs %v", atoms, again)
	}
}
