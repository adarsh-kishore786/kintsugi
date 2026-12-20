package infra

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// faultFamily groups fault kinds for attack-cell targeting.
type faultFamily struct {
	Name  string
	Kinds []string
}

var faultFamilies = []faultFamily{
	{Name: "crash-restart", Kinds: []string{"crash", "restart"}},
	{Name: "partition-heal", Kinds: []string{"partition", "heal"}},
	{Name: "delay", Kinds: []string{"delay"}},
	{Name: "drop-duplicate-reorder", Kinds: []string{"drop", "duplicate", "reorder"}},
}

// attackCell is one target niche: a target invariant crossed with a fault
// family. The free cell lets an agent choose any invariant and family.
type attackCell struct {
	Key       string   `json:"key"`
	Invariant string   `json:"invariant,omitempty"`
	Family    string   `json:"family,omitempty"`
	Faults    []string `json:"faults,omitempty"`
	Free      bool     `json:"free,omitempty"`
}

var freeCell = attackCell{Key: "free", Free: true}

func allCells() []attackCell {
	var out []attackCell
	for _, inv := range attackableInvariants {
		for _, fam := range faultFamilies {
			out = append(out, attackCell{
				Key:       inv + "|" + fam.Name,
				Invariant: inv,
				Family:    fam.Name,
				Faults:    append([]string(nil), fam.Kinds...),
			})
		}
	}
	return out
}

// cellStats is the persisted coverage state for one cell.
type cellStats struct {
	Cell     string `json:"cell"`
	Attempts int    `json:"attempts"`
	Admitted int    `json:"admitted"`
	BestFile string `json:"bestFile,omitempty"`
	LastFile string `json:"lastFile,omitempty"`
	LastGen  int    `json:"lastGeneration,omitempty"`
}

func cellLedgerPath(resultsDir string) string {
	return filepath.Join(resultsDir, "cells.jsonl")
}

func loadCellLedger(resultsDir string) map[string]cellStats {
	out := map[string]cellStats{}
	raw, err := os.ReadFile(cellLedgerPath(resultsDir))
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var st cellStats
		if json.Unmarshal([]byte(line), &st) == nil && st.Cell != "" {
			out[st.Cell] = st
		}
	}
	return out
}

func saveCellLedger(resultsDir string, ledger map[string]cellStats) error {
	if err := os.MkdirAll(resultsDir, 0o755); err != nil {
		return err
	}
	keys := make([]string, 0, len(ledger))
	for k := range ledger {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		raw, err := json.Marshal(ledger[k])
		if err != nil {
			return err
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	return os.WriteFile(cellLedgerPath(resultsDir), []byte(b.String()), 0o644)
}

// assignCells picks one target cell per attack agent slot. It randomly
// selects three of the five attackable safety invariants for the cycle
// (all five when the fan-out needs more than 12 unique cells) and assigns
// unique invariant/fault-family cells without replacement. Selection is
// weighted toward under-attempted and under-admitted cells and spreads
// choices across invariants and fault families. liveness-floor is never
// in the cell universe.
func assignCells(ledger map[string]cellStats, fanout int) []attackCell {
	return assignCellsRand(ledger, fanout, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
}

func assignCellsRand(ledger map[string]cellStats, fanout int, rng *rand.Rand) []attackCell {
	if fanout <= 0 {
		return nil
	}
	cells := allCells()
	if len(cells) == 0 {
		return nil
	}
	nInv := 3
	if fanout > nInv*len(faultFamilies) {
		nInv = len(attackableInvariants)
	}
	focus := pickFocusInvariants(ledger, nInv, rng)
	allowed := map[string]bool{}
	for _, inv := range focus {
		allowed[inv] = true
	}
	remaining := make([]attackCell, 0, len(focus)*len(faultFamilies))
	for _, c := range cells {
		if allowed[c.Invariant] {
			remaining = append(remaining, c)
		}
	}

	out := make([]attackCell, 0, fanout)
	chosenInv := map[string]int{}
	chosenFam := map[string]int{}
	for len(out) < fanout && len(remaining) > 0 {
		weights := make([]float64, len(remaining))
		total := 0.0
		for i, c := range remaining {
			st := ledger[c.Key]
			w := 1.0/(1.0+float64(st.Attempts)) + 0.5/(1.0+float64(st.Admitted))
			w /= float64(1 + chosenInv[c.Invariant])
			w /= float64(1 + chosenFam[c.Family])
			w *= 0.5 + rng.Float64()
			weights[i] = w
			total += w
		}
		pick := weightedIndex(weights, total, rng)
		c := remaining[pick]
		out = append(out, c)
		chosenInv[c.Invariant]++
		chosenFam[c.Family]++
		remaining = append(remaining[:pick], remaining[pick+1:]...)
	}
	// Scale runs can exceed the 20-cell universe; only then allow repeats.
	for len(out) < fanout {
		out = append(out, cells[rng.IntN(len(cells))])
	}
	return out
}

func pickFocusInvariants(ledger map[string]cellStats, n int, rng *rand.Rand) []string {
	attempts := map[string]int{}
	admitted := map[string]int{}
	for key, st := range ledger {
		if i := strings.IndexByte(key, '|'); i > 0 {
			inv := key[:i]
			attempts[inv] += st.Attempts
			admitted[inv] += st.Admitted
		}
	}
	remaining := append([]string(nil), attackableInvariants...)
	out := make([]string, 0, n)
	for len(out) < n && len(remaining) > 0 {
		weights := make([]float64, len(remaining))
		total := 0.0
		for i, inv := range remaining {
			w := 1.0/(1.0+float64(attempts[inv])) + 0.75/(1.0+float64(admitted[inv]))
			w *= 0.5 + rng.Float64()
			weights[i] = w
			total += w
		}
		pick := weightedIndex(weights, total, rng)
		out = append(out, remaining[pick])
		remaining = append(remaining[:pick], remaining[pick+1:]...)
	}
	return out
}

func weightedIndex(weights []float64, total float64, rng *rand.Rand) int {
	if total <= 0 {
		return rng.IntN(len(weights))
	}
	r := rng.Float64() * total
	acc := 0.0
	for i, w := range weights {
		acc += w
		if r <= acc {
			return i
		}
	}
	return len(weights) - 1
}

// pickParent returns one parent schedule for a mutation attempt: the
// cell's best admitted schedule, else its latest valid schedule, else a
// sibling cell's best. It never returns the global recency list.
func pickParent(cell attackCell, ledger map[string]cellStats, suiteDir, nearMissDir string) *suiteEntry {
	try := func(name string) *suiteEntry {
		if name == "" {
			return nil
		}
		for _, dir := range []string{suiteDir, nearMissDir} {
			raw, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			return &suiteEntry{Name: name, Raw: compactJSON(raw)}
		}
		return nil
	}
	if !cell.Free {
		if st, ok := ledger[cell.Key]; ok {
			if e := try(st.BestFile); e != nil {
				return e
			}
			if e := try(st.LastFile); e != nil {
				return e
			}
		}
		// Sibling cells with the same invariant, sorted by cell key.
		keys := make([]string, 0, len(ledger))
		for k := range ledger {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if k == cell.Key || !strings.HasPrefix(k, cell.Invariant+"|") {
				continue
			}
			st := ledger[k]
			if e := try(st.BestFile); e != nil {
				return e
			}
			if e := try(st.LastFile); e != nil {
				return e
			}
		}
		return nil
	}
	// Free cell: use the first near-miss, else nothing.
	entries, err := os.ReadDir(nearMissDir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if entry := try(e.Name()); entry != nil {
			return entry
		}
	}
	return nil
}
