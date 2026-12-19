package infra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// archiveEntry is one generation in the store archive.
type archiveEntry struct {
	Generation      int     `json:"generation"`
	Branch          string  `json:"branch"`
	Commit          string  `json:"commit"`
	FullCommit      string  `json:"fullCommit,omitempty"`
	SnapshotDir     string  `json:"snapshotDir,omitempty"`
	Passed          int     `json:"passed"`
	Total           int     `json:"total"`
	HeldoutPassed   int     `json:"heldoutPassed,omitempty"`
	HeldoutTotal    int     `json:"heldoutTotal,omitempty"`
	MsgsPerWrite    float64 `json:"msgsPerWrite,omitempty"`
	TicksP95        int64   `json:"ticksP95,omitempty"`
	TicksReadP95    int64   `json:"ticksReadP95,omitempty"`
	ThroughputAtSla float64 `json:"throughputAtSla,omitempty"`
	RecoveryP95     int64   `json:"recoveryTicksP95,omitempty"`
	DurableAmp      float64 `json:"durableAmp,omitempty"`
	ReadAmp         float64 `json:"readAmp,omitempty"`
	DiffHash        string  `json:"diffHash,omitempty"`
	Accepted        bool    `json:"accepted"`
	Detail          string  `json:"detail,omitempty"`
}

type archiveFile struct {
	Entries []archiveEntry `json:"entries"`
}

func archivePath(resultsDir string) string {
	return filepath.Join(filepath.Dir(resultsDir), "archive.json")
}

func loadArchive(resultsDir string) *archiveFile {
	a := &archiveFile{}
	raw, err := os.ReadFile(archivePath(resultsDir))
	if err != nil {
		return a
	}
	_ = json.Unmarshal(raw, a)
	return a
}

func (a *archiveFile) save(resultsDir string) error {
	raw, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(archivePath(resultsDir), append(raw, '\n'), 0o644)
}

func (a *archiveFile) append(entry archiveEntry) {
	a.Entries = append(a.Entries, entry)
}

// snapshotStore copies the store package files into an archive snapshot
// directory so archived variants can be evaluated later (discrimination
// checks, stepping-stone branching).
func snapshotStore(storeDir, resultsDir string, gen int) (string, error) {
	dir := filepath.Join(filepath.Dir(resultsDir), "archive", "testdata", "gen-"+pad3(gen))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		name := e.Name()
		isGo := len(name) > 3 && name[len(name)-3:] == ".go"
		isTest := len(name) > 8 && name[len(name)-8:] == "_test.go"
		if e.IsDir() || (!isGo && name != "contract.md") || isTest {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(storeDir, e.Name()))
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), raw, 0o644); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func pad3(n int) string {
	s := "000" + itoa(n)
	return s[len(s)-3:]
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// archiveStoreDirsForBase returns existing snapshot directories (most
// recent first, capped) for discrimination checks, excluding the entry
// that equals the current base branch (the store under test).
func archiveStoreDirsForBase(resultsDir, baseBranch string, capN int) []string {
	a := loadArchive(resultsDir)
	var out []string
	for i := len(a.Entries) - 1; i >= 0 && len(out) < capN; i-- {
		e := a.Entries[i]
		if e.SnapshotDir == "" || (baseBranch != "" && e.Branch == baseBranch) {
			continue
		}
		if _, err := os.Stat(e.SnapshotDir); err == nil {
			out = append(out, e.SnapshotDir)
		}
	}
	return out
}

// bestAncestor returns the accepted archive entry with the best quality:
// highest pass ratio, then lowest msgs/write. Empty if none.
func bestAncestor(resultsDir string) (archiveEntry, bool) {
	a := loadArchive(resultsDir)
	var candidates []archiveEntry
	for _, e := range a.Entries {
		if e.Accepted && e.FullCommit != "" {
			candidates = append(candidates, e)
		}
	}
	if len(candidates) == 0 {
		return archiveEntry{}, false
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		ri := ratio(candidates[i])
		rj := ratio(candidates[j])
		if ri != rj {
			return ri > rj
		}
		return candidates[i].MsgsPerWrite < candidates[j].MsgsPerWrite
	})
	return candidates[0], true
}

func ratio(e archiveEntry) float64 {
	if e.Total == 0 {
		return 0
	}
	return float64(e.Passed) / float64(e.Total)
}

// deltaGapStreak returns how many of the most recent archive entries have
// a train-vs-heldout gap above 15pp. Used to freeze suite growth when the
// train suite drifts away from the sealed held-out family (overfitting).
func deltaGapStreak(resultsDir string) int {
	a := loadArchive(resultsDir)
	streak := 0
	for i := len(a.Entries) - 1; i >= 0; i-- {
		e := a.Entries[i]
		if e.HeldoutTotal == 0 || e.Total == 0 {
			continue
		}
		train := 100 * float64(e.Passed) / float64(e.Total)
		held := 100 * float64(e.HeldoutPassed) / float64(e.HeldoutTotal)
		if train-held > 15 {
			streak++
		} else {
			break
		}
	}
	return streak
}
