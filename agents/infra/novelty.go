package infra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// atomLedger tracks protocol-state atoms seen across runs. It is the
// harness-side novelty signal for the attack loop (R7 stand-in).
type atomLedger struct {
	path string
	seen map[string]bool
}

type ledgerFile struct {
	Seen []string `json:"seen"`
}

func loadAtomLedger(resultsDir string) *atomLedger {
	l := &atomLedger{
		path: filepath.Join(resultsDir, "fingerprint.json"),
		seen: map[string]bool{},
	}
	raw, err := os.ReadFile(l.path)
	if err != nil {
		return l
	}
	var lf ledgerFile
	if json.Unmarshal(raw, &lf) != nil {
		return l
	}
	for _, a := range lf.Seen {
		l.seen[a] = true
	}
	return l
}

// observe returns the atoms not seen before (sorted, capped) and records
// all given atoms in the ledger.
func (l *atomLedger) observe(atoms []string) []string {
	var fresh []string
	for _, a := range atoms {
		if a == "" || l.seen[a] {
			continue
		}
		l.seen[a] = true
		fresh = append(fresh, a)
	}
	sort.Strings(fresh)
	if len(fresh) > limitMaxNewAtoms {
		fresh = fresh[:limitMaxNewAtoms]
	}
	return fresh
}

func (l *atomLedger) save() error {
	seen := make([]string, 0, len(l.seen))
	for a := range l.seen {
		seen = append(seen, a)
	}
	sort.Strings(seen)
	raw, err := json.MarshalIndent(ledgerFile{Seen: seen}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(l.path, append(raw, '\n'), 0o644)
}
