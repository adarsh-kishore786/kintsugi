package infra

import (
	"strings"
	"testing"
)

func TestAssignCellsDeterministic(t *testing.T) {
	ledger := map[string]cellStats{}
	a := assignCells(ledger, 6)
	b := assignCells(ledger, 6)
	if len(a) != 6 || len(b) != 6 {
		t.Fatalf("assignCells length = %d/%d, want 6", len(a), len(b))
	}
	nonFree := map[string]bool{}
	free := 0
	for i := range a {
		if a[i].Key != b[i].Key {
			t.Fatalf("slot %d: %q != %q (nondeterministic)", i, a[i].Key, b[i].Key)
		}
		if a[i].Free {
			free++
			continue
		}
		if nonFree[a[i].Key] {
			t.Fatalf("duplicate cell %q in one fan-out", a[i].Key)
		}
		nonFree[a[i].Key] = true
	}
	if free != 1 {
		t.Fatalf("free slots = %d, want 1", free)
	}
	if len(nonFree) != 5 {
		t.Fatalf("distinct target cells = %d, want 5", len(nonFree))
	}
	// Mark the assigned cells as attempted; the next fan-out must move to
	// fresh empty cells instead of repeating them.
	for k := range nonFree {
		ledger[k] = cellStats{Cell: k, Attempts: 1, LastGen: 1}
	}
	c := assignCells(ledger, 6)
	fresh := 0
	for _, cell := range c {
		if cell.Free {
			continue
		}
		if !nonFree[cell.Key] {
			fresh++
		}
	}
	// Empty quota for fan-out 6 is 3; the 2 sparse slots may revisit the
	// previously attempted cells.
	if fresh < 3 {
		t.Fatalf("fresh empty cells = %d, want >= 3", fresh)
	}
}

func TestAssignCellsSparseQuota(t *testing.T) {
	ledger := map[string]cellStats{}
	cells := allCells()
	for i, c := range cells {
		st := cellStats{Cell: c.Key, Attempts: 1}
		if i < 12 {
			st.Admitted = 1
		}
		ledger[c.Key] = st
	}
	out := assignCells(ledger, 10)
	if len(out) != 10 {
		t.Fatalf("assignCells length = %d, want 10", len(out))
	}
	for _, c := range out {
		if c.Free {
			continue
		}
		if ledger[c.Key].Admitted != 0 {
			t.Fatalf("expected sparse cell, got occupied %s", c.Key)
		}
	}
}

func TestModeTemperatureDefaults(t *testing.T) {
	cases := map[string]float64{
		"hypothesis": 0.8,
		"mutation":   0.2,
		"swarm":      1.0,
	}
	for mode, want := range cases {
		if got := modeTemperature(mode, -1); got != want {
			t.Fatalf("modeTemperature(%q, -1) = %v, want %v", mode, got, want)
		}
	}
	if got := modeTemperature("hypothesis", 0.5); got != 0.5 {
		t.Fatalf("override ignored: got %v", got)
	}
}

func TestBudgetNoteTiers(t *testing.T) {
	hs := &healSession{cfg: healConfig{MaxModelCalls: 10}}
	hs.modelSeq = 3
	if n := hs.budgetNote(); !strings.Contains(n, "3/10") || !strings.Contains(n, "keep exploring") {
		t.Fatalf("early note = %q", n)
	}
	hs.modelSeq = 6
	if n := hs.budgetNote(); !strings.Contains(n, "6/10") || !strings.Contains(n, "start converging") {
		t.Fatalf("mid note = %q", n)
	}
	hs.modelSeq = 9
	if n := hs.budgetNote(); !strings.Contains(n, "9/10") || !strings.Contains(n, "last call") {
		t.Fatalf("final note = %q", n)
	}
}
