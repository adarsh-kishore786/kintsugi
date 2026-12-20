package infra

import (
	"encoding/json"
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
	for _, inv := range invariantOrder {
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

// assignCells picks one target cell per attack agent slot. The split is
// deterministic: about 50% empty cells (never attempted), 30% sparse
// cells (attempted, zero admissions), 20% free exploration. Selection is
// driven by ledger state, so later cycles move to new cells.
func assignCells(ledger map[string]cellStats, fanout int) []attackCell {
	if fanout <= 0 {
		return nil
	}
	cells := allCells()
	freeN := (fanout + 2) / 5
	remaining := fanout - freeN
	emptyN := (remaining + 1) / 2
	sparseN := remaining - emptyN

	var empty, sparse, occupied []attackCell
	for _, c := range cells {
		st := ledger[c.Key]
		switch {
		case st.Attempts == 0:
			empty = append(empty, c)
		case st.Admitted == 0:
			sparse = append(sparse, c)
		default:
			occupied = append(occupied, c)
		}
	}
	sortCells := func(list []attackCell) {
		sort.SliceStable(list, func(i, j int) bool {
			si, sj := ledger[list[i].Key], ledger[list[j].Key]
			if si.Attempts != sj.Attempts {
				return si.Attempts < sj.Attempts
			}
			if si.Admitted != sj.Admitted {
				return si.Admitted < sj.Admitted
			}
			if si.LastGen != sj.LastGen {
				return si.LastGen < sj.LastGen
			}
			return list[i].Key < list[j].Key
		})
	}
	sortCells(empty)
	sortCells(sparse)
	sortCells(occupied)

	var out []attackCell
	take := func(n int, pools ...*[]attackCell) {
		for n > 0 {
			progressed := false
			for _, p := range pools {
				if len(*p) > 0 {
					out = append(out, (*p)[0])
					*p = (*p)[1:]
					n--
					progressed = true
					break
				}
			}
			if !progressed {
				break
			}
		}
	}
	take(emptyN, &empty, &sparse, &occupied)
	take(sparseN, &sparse, &empty, &occupied)
	for i := 0; i < freeN; i++ {
		out = append(out, freeCell)
	}
	for len(out) < fanout {
		out = append(out, freeCell)
	}
	return out[:fanout]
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
