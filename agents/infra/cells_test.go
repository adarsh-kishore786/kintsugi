package infra

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func TestAssignCellsUniqueAndNoLiveness(t *testing.T) {
	ledger := map[string]cellStats{}
	rng := rand.New(rand.NewPCG(7, 11))
	for round := 0; round < 50; round++ {
		out := assignCellsRand(ledger, 6, rng)
		if len(out) != 6 {
			t.Fatalf("assignCells length = %d, want 6", len(out))
		}
		seen := map[string]bool{}
		invs := map[string]bool{}
		for _, c := range out {
			if c.Invariant == "liveness-floor" || !isAttackableInvariant(c.Invariant) {
				t.Fatalf("unattackable invariant assigned: %+v", c)
			}
			if seen[c.Key] {
				t.Fatalf("duplicate cell %q in one fan-out", c.Key)
			}
			seen[c.Key] = true
			invs[c.Invariant] = true
		}
		if len(invs) > 3 {
			t.Fatalf("fan-out spans %d invariants, want <= 3 (pick 3 of 5)", len(invs))
		}
	}
}

func TestAllCellsExcludeLivenessFloor(t *testing.T) {
	for _, c := range allCells() {
		if c.Invariant == "liveness-floor" {
			t.Fatalf("liveness-floor leaked into cell universe: %+v", c)
		}
		if !isAttackableInvariant(c.Invariant) {
			t.Fatalf("unattackable invariant in cell universe: %+v", c)
		}
	}
}

func TestAssignCellsSparsePreference(t *testing.T) {
	ledger := map[string]cellStats{}
	for _, c := range allCells() {
		ledger[c.Key] = cellStats{Cell: c.Key, Attempts: 1, Admitted: 1}
	}
	// Leave only the delay cells unadmitted so weighted selection prefers them.
	for _, c := range allCells() {
		if c.Family == "delay" {
			ledger[c.Key] = cellStats{Cell: c.Key, Attempts: 1, Admitted: 0}
		}
	}
	rng := rand.New(rand.NewPCG(3, 5))
	out := assignCellsRand(ledger, 6, rng)
	if len(out) != 6 {
		t.Fatalf("assignCells length = %d, want 6", len(out))
	}
	delay := 0
	seen := map[string]bool{}
	for _, c := range out {
		if seen[c.Key] {
			t.Fatalf("duplicate cell %q", c.Key)
		}
		seen[c.Key] = true
		if c.Invariant == "liveness-floor" {
			t.Fatalf("liveness-floor assigned")
		}
		if c.Family == "delay" {
			delay++
		}
	}
	if delay == 0 {
		t.Fatalf("expected sparse delay cells to be preferred, got %+v", out)
	}
}

func TestModeTemperatureDefaults(t *testing.T) {
	cases := map[string]float64{
		"hypothesis": 0.9,
		"mutation":   0.6,
		"swarm":      1.2,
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
