package attack

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack/internal"
)

// GenerateOptions controls deterministic schedule generation.
type GenerateOptions struct {
	Seed      int64
	Count     int
	Profile   string
	Out       string
	SeedSuite bool
}

// GeneratedSchedule describes one generated schedule file.
type GeneratedSchedule struct {
	Hash string `json:"hash"`
	Path string `json:"path"`
	Seed int64  `json:"seed"`
}

// GenerateResult is the result of one attack generate invocation.
type GenerateResult struct {
	Seed           int64               `json:"seed"`
	Profile        string              `json:"profile"`
	Out            string              `json:"out"`
	Count          int                 `json:"count"`
	SeededExisting bool                `json:"seeded_existing,omitempty"`
	Generated      []GeneratedSchedule `json:"generated"`
}

// ValidProfile reports whether profile is one of the generator profiles.
func ValidProfile(profile string) bool {
	switch profile {
	case "crash-only", "partition-heavy", "delay-reorder", "mixed":
		return true
	}
	return false
}

// Generate deterministically produces Count schedules for Profile, writes
// them create-only as <content-hash>.json under Out, and returns their ids.
func Generate(opts GenerateOptions) (GenerateResult, error) {
	if opts.Count <= 0 {
		return GenerateResult{}, fmt.Errorf("count must be > 0")
	}
	if !ValidProfile(opts.Profile) {
		return GenerateResult{}, fmt.Errorf("unknown profile %q (want crash-only|partition-heavy|delay-reorder|mixed)", opts.Profile)
	}
	out := filepath.Clean(opts.Out)
	if !isSuiteDir(out) {
		return GenerateResult{}, fmt.Errorf("out %q is not a suite seeding directory (want suites/train or suites/heldout)", opts.Out)
	}

	existing := 0
	if entries, err := os.ReadDir(out); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
				existing++
			}
		}
	} else if !os.IsNotExist(err) {
		return GenerateResult{}, err
	}
	if existing > 0 && !opts.SeedSuite {
		return GenerateResult{}, fmt.Errorf("refusing to add to existing suite %s without --seed-suite", out)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return GenerateResult{}, err
	}

	res := GenerateResult{
		Seed:           opts.Seed,
		Profile:        opts.Profile,
		Out:            out,
		Count:          opts.Count,
		SeededExisting: existing > 0,
		Generated:      make([]GeneratedSchedule, 0, opts.Count),
	}
	for i := 0; i < opts.Count; i++ {
		sched := generateOne(opts.Seed+int64(i), opts.Profile, i)
		hash, err := ContentHash(sched)
		if err != nil {
			return GenerateResult{}, err
		}
		raw, err := json.MarshalIndent(sched, "", "  ")
		if err != nil {
			return GenerateResult{}, err
		}
		raw = append(raw, '\n')
		path := filepath.Join(out, hash+".json")
		if err := writeExclusive(path, raw); err != nil {
			return GenerateResult{}, err
		}
		res.Generated = append(res.Generated, GeneratedSchedule{Hash: hash, Path: path, Seed: sched.Seed})
	}
	return res, nil
}

func isSuiteDir(path string) bool {
	clean := filepath.ToSlash(filepath.Clean(path))
	clean = strings.TrimPrefix(clean, "./")
	return clean == "suites/train" || clean == "suites/heldout" ||
		strings.HasSuffix(clean, "/suites/train") || strings.HasSuffix(clean, "/suites/heldout")
}

func writeExclusive(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("refusing to overwrite existing file %s", path)
		}
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// generateOne builds one valid schedule. It starts with a guaranteed clean
// window (put then get of the same key, >= MinCleanWindowTicks apart), then
// appends legal profile-specific faults and extra client operations.
func generateOne(seed int64, profile string, index int) sim.Schedule {
	rng := rand.New(rand.NewSource(seed*1000003 + int64(index)))
	events := []sim.Event{
		{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k0", Value: "v0", To: 0}},
		{At: 12, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k0", To: 1}},
	}
	tracker := internal.NewFaultTracker(3)
	tick := int64(30)
	nextOp := 3
	nextClient := 2

	faultSlots := 2 + rng.Intn(3)
	for slot := 0; slot < faultSlots; slot++ {
		if f, ok := pickFault(rng, profile, tracker); ok {
			events = append(events, sim.Event{At: tick, Fault: &f})
			tick += int64(4 + rng.Intn(5))
		}

		// Interleave one client operation after most faults.
		if slot < faultSlots-1 || rng.Intn(2) == 0 {
			kind := []string{"put", "get", "delete"}[rng.Intn(3)]
			key := fmt.Sprintf("k%d", rng.Intn(3))
			op := &sim.Op{
				ID:     nextOp,
				Client: nextClient,
				Kind:   kind,
				Key:    key,
				To:     rng.Intn(3),
			}
			if kind == "put" {
				op.Value = fmt.Sprintf("v%d", nextOp)
			}
			events = append(events, sim.Event{At: tick, Op: op})
			nextOp++
			nextClient = 1 + rng.Intn(3)
			tick += int64(2 + rng.Intn(5))
		}
	}

	// Ensure events are in tick order; same-tick ties keep insertion order.
	sort.SliceStable(events, func(i, j int) bool { return events[i].At < events[j].At })
	return sim.Schedule{Seed: seed, Nodes: 3, Events: events}
}

func pickFault(rng *rand.Rand, profile string, tracker *internal.FaultTracker) (sim.Fault, bool) {
	var kinds []string
	switch profile {
	case "crash-only":
		kinds = []string{"crash", "restart"}
	case "partition-heavy":
		kinds = []string{"partition", "heal"}
	case "delay-reorder":
		kinds = []string{"delay", "drop", "duplicate", "reorder"}
	default:
		kinds = []string{"crash", "restart", "partition", "heal", "delay", "drop", "duplicate", "reorder"}
	}

	for attempt := 0; attempt < 24; attempt++ {
		kind := kinds[rng.Intn(len(kinds))]
		f := sim.Fault{Kind: kind}
		switch kind {
		case "crash", "restart":
			f.Node = rng.Intn(3)
		case "partition":
			f.A, f.B = randomLink(rng)
		case "heal":
			f.A, f.B = randomLink(rng)
		case "delay":
			f.A, f.B = randomLink(rng)
			f.Ticks = int64(1 + rng.Intn(5))
		case "drop", "duplicate", "reorder":
			f.A, f.B = randomLink(rng)
		}
		if !tracker.CanApply(f) {
			// For crash/restart and partition/heal, scan for any legal
			// choice before giving up on this slot.
			if kind == "crash" || kind == "restart" {
				found := false
				for n := 0; n < 3; n++ {
					cand := sim.Fault{Kind: kind, Node: n}
					if tracker.CanApply(cand) {
						f, found = cand, true
						break
					}
				}
				if !found {
					continue
				}
			} else if kind == "partition" || kind == "heal" {
				found := false
				for a := 0; a < 3 && !found; a++ {
					for b := a + 1; b < 3; b++ {
						cand := sim.Fault{Kind: kind, A: a, B: b}
						if tracker.CanApply(cand) {
							f, found = cand, true
							break
						}
					}
				}
				if !found {
					continue
				}
			} else {
				continue
			}
		}
		if tracker.Apply(f) == nil {
			return f, true
		}
	}
	return sim.Fault{}, false
}

func randomLink(rng *rand.Rand) (int, int) {
	links := [][2]int{{0, 1}, {0, 2}, {1, 2}}
	l := links[rng.Intn(len(links))]
	return l[0], l[1]
}
