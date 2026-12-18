package orchestrate

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

// FeedbackRecord is the per-schedule steering signal for one generation.
type FeedbackRecord struct {
	Generation int    `json:"generation"`
	Schedule   string `json:"schedule"`
	Hash       string `json:"hash"`
	Provenance any    `json:"provenance,omitempty"`

	Pass      bool   `json:"pass"`
	Invariant string `json:"invariant,omitempty"`
	Op        int    `json:"op,omitempty"`
	TraceLine int    `json:"trace_line,omitempty"`
	Detail    string `json:"detail,omitempty"`

	WallTime string `json:"wall_time"` // telemetry only, never identity-bearing
	WallMs   int64  `json:"wall_ms"`

	Atoms     []string `json:"atoms"`
	NewAtoms  []string `json:"new_atoms"`
	AtomCount int      `json:"atom_count"`
}

// FeedbackOptions configures one orchestrate feedback query.
type FeedbackOptions struct {
	Root       string
	Generation int
	Schedule   string
}

// Feedback returns one record per admitted schedule of the generation,
// in manifest order, optionally filtered to one schedule id.
// It is read-only: stored runs are read when present and schedules are
// re-run in memory only when no matching trace artifact exists.
func Feedback(opts FeedbackOptions) ([]FeedbackRecord, error) {
	if opts.Generation <= 0 {
		return nil, fmt.Errorf("generation must be > 0")
	}
	manifestPath := ManifestPath(opts.Root)
	manifest, err := LoadManifest(manifestPath)
	if err != nil {
		return nil, err
	}

	priorAtoms := make(map[string]bool)
	current := make([]ManifestEntry, 0, len(manifest))
	for _, e := range manifest {
		if e.Generation == opts.Generation {
			if opts.Schedule == "" || matchesScheduleID(opts.Schedule, e.Hash) {
				current = append(current, e)
			}
			continue
		}
		if e.Generation < opts.Generation {
			for _, atom := range priorFeedbackAtoms(opts.Root, e.Hash) {
				priorAtoms[atom] = true
			}
		}
	}

	records := make([]FeedbackRecord, 0, len(current))
	for _, e := range current {
		sched, err := loadTrainSchedule(opts.Root, e.Hash)
		if err != nil {
			return nil, err
		}
		run, wallTime, wallMs, err := runForFeedback(opts.Root, sched)
		if err != nil {
			return nil, err
		}

		atoms := atomsForRun(sched, run)
		atoms = sortedUnique(atoms)

		newAtoms := make([]string, 0, len(atoms))
		for _, a := range atoms {
			if !priorAtoms[a] {
				newAtoms = append(newAtoms, a)
			}
		}
		if cap := attack.MaxNewAtoms(); cap < len(newAtoms) {
			newAtoms = newAtoms[:cap]
		}

		rec := FeedbackRecord{
			Generation: opts.Generation,
			Schedule:   e.Hash,
			Hash:       e.Hash,
			Provenance: e.Provenance,
			Pass:       run.Verdict.Pass,
			Invariant:  run.Verdict.Invariant,
			Op:         run.Verdict.Op,
			TraceLine:  run.Verdict.TraceLine,
			Detail:     run.Verdict.Detail,
			WallTime:   wallTime,
			WallMs:     wallMs,
			Atoms:      atoms,
			NewAtoms:   newAtoms,
			AtomCount:  len(atoms),
		}
		records = append(records, rec)
	}
	return records, nil
}

// runForFeedback prefers the stored runs/<schedule>/<store-hash> artifact
// and falls back to an in-memory rerun without writing anything. A corrupt
// stored artifact is an error, never a silent rerun.
func runForFeedback(root string, s sim.Schedule) (verify.RunResult, string, int64, error) {
	rec, ok, err := LoadRun(root, s)
	if err != nil {
		return verify.RunResult{}, "", 0, err
	}
	if ok {
		return verify.RunResult{
			Trace:     rec.Trace,
			Verdict:   rec.Verdict,
			Truncated: rec.Truncated,
		}, rec.WallTime, rec.WallMs, nil
	}
	start := time.Now()
	run, err := verify.Run(s)
	if err != nil {
		return verify.RunResult{}, "", 0, err
	}
	return run, start.UTC().Format(time.RFC3339), time.Since(start).Milliseconds(), nil
}

func matchesScheduleID(arg, hash string) bool {
	if arg == hash {
		return true
	}
	name := strings.TrimSuffix(filepath.Base(arg), ".json")
	return name == hash || name+".json" == hash
}

func loadTrainSchedule(root, hash string) (sim.Schedule, error) {
	path := filepath.Join(root, "suites", "train", hash+".json")
	s, err := sim.LoadSchedule(path)
	if err != nil {
		return sim.Schedule{}, fmt.Errorf("schedule %s: %w", hash, err)
	}
	return s, nil
}

// priorFeedbackAtoms computes the full atom set for one earlier-generation
// schedule, preferring its stored run artifact.
func priorFeedbackAtoms(root, hash string) []string {
	s, err := loadTrainSchedule(root, hash)
	if err != nil {
		return nil
	}
	run, _, _, err := runForFeedback(root, s)
	if err != nil {
		return nil
	}
	return atomsForRun(s, run)
}

// atomsForRun returns the fingerprint atoms of one schedule + trace run:
// operation/fault coverage, trace effect coverage, the failure prefix
// shape, and the verdict atom.
func atomsForRun(s sim.Schedule, run verify.RunResult) []string {
	atoms := scheduleOnlyAtoms(s)
	for _, e := range run.Trace {
		if e.Kind == "" {
			continue
		}
		atoms = append(atoms, "trace:"+e.Kind)
	}
	prefixLine := len(run.Trace)
	if !run.Verdict.Pass && run.Verdict.TraceLine > 0 && run.Verdict.TraceLine <= len(run.Trace) {
		prefixLine = run.Verdict.TraceLine
	}
	if prefixLine > 0 {
		atoms = append(atoms, "prefix-shape:"+prefixShape(run.Trace, prefixLine))
	}
	if !run.Verdict.Pass {
		atoms = append(atoms, "failure:"+run.Verdict.Invariant)
	} else {
		atoms = append(atoms, "verdict:pass")
	}
	return atoms
}

func scheduleOnlyAtoms(s sim.Schedule) []string {
	var atoms []string
	for _, ev := range s.Events {
		if op := ev.Op; op != nil {
			atoms = append(atoms, "op:"+op.Kind)
		}
		if f := ev.Fault; f != nil {
			atoms = append(atoms, "fault:"+f.Kind)
		}
	}
	return sortedUnique(atoms)
}

// prefixShape summarizes the normalized kind sequence of the trace prefix
// up to line (1-based), capped for stability.
func prefixShape(trace verify.Trace, line int) string {
	if line > len(trace) {
		line = len(trace)
	}
	kinds := make([]string, 0, line)
	for i := 0; i < line; i++ {
		kinds = append(kinds, trace[i].Kind)
	}
	const maxKinds = 12
	if len(kinds) > maxKinds {
		kinds = append(kinds[:maxKinds], fmt.Sprintf("…+%d", len(kinds)-maxKinds))
	}
	return strings.Join(kinds, ",")
}

func sortedUnique(in []string) []string {
	sort.Strings(in)
	out := in[:0]
	var prev string
	for i, a := range in {
		if i == 0 || a != prev {
			out = append(out, a)
		}
		prev = a
	}
	if out == nil {
		out = []string{}
	}
	return out
}
