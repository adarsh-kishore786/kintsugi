package infra

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

// generatorProfile names a fault mix for the seeded schedule generator.
type generatorProfile struct {
	name         string
	faultWeights map[string]int // fault kind -> relative weight
	windowBias   int            // higher = rarer faults (more ops between)
}

var generatorProfiles = []generatorProfile{
	{name: "crash", faultWeights: map[string]int{"crash": 3, "restart": 3}, windowBias: 3},
	{name: "partition", faultWeights: map[string]int{"partition": 3, "heal": 3}, windowBias: 3},
	{name: "delay-reorder", faultWeights: map[string]int{"delay": 3, "reorder": 2, "drop": 1, "duplicate": 1}, windowBias: 3},
	{name: "mixed", faultWeights: map[string]int{
		"crash": 1, "restart": 1, "partition": 1, "heal": 1,
		"delay": 2, "reorder": 1, "drop": 1, "duplicate": 1,
	}, windowBias: 4},
}

// generateSchedule produces one deterministic schedule for a profile and
// seed. Guarantees the non-degeneracy floor: at least one fault-free
// window of >= limitMinCleanWindowTicks with a put followed by a later
// get of the same key, and no faults between. Fault events are
// state-legal (crash only running nodes, restart only crashed, heal only
// partitioned links).
func generateSchedule(seed int64, profile string) (sim.Schedule, error) {
	p := findProfile(profile)
	rng := rand.New(rand.NewPCG(uint64(seed), 0x51ee2a7b))
	sched := sim.Schedule{Seed: seed, Nodes: limitNodes}

	// The clean window: put k at putAt, get k at getAt, no faults between.
	putAt := int64(5 + rng.IntN(5))
	getAt := putAt + int64(limitMinCleanWindowTicks+1+rng.IntN(10))
	key := fmt.Sprintf("k%d", 1+rng.IntN(4))
	client := 1 + rng.IntN(limitClientMax-1)
	sched.Events = append(sched.Events,
		sim.Event{At: putAt, Op: &sim.Op{ID: 1, Client: client, Kind: "put", Key: key,
			Value: fmt.Sprintf("v%d", 1+rng.IntN(100)), To: rng.IntN(limitNodes)}},
		sim.Event{At: getAt, Op: &sim.Op{ID: 2, Client: client, Kind: "get", Key: key, To: rng.IntN(limitNodes)}},
	)

	crashed := map[int]bool{}
	partitioned := map[[2]int]bool{}
	nextID := 3
	faultKinds := weightedKinds(p.faultWeights)

	// Zone rules (validator: clean window needs no fault events between
	// put and get, and no active crash/partition during it):
	//   t < putAt  -> client ops only (keeps the window clean);
	//   t > getAt  -> ops + state-legal faults.
	for t := int64(1); t < 120 && len(sched.Events) < 14; t += int64(1 + rng.IntN(4)) {
		if t >= putAt && t <= getAt {
			t = getAt
			continue
		}
		if t < putAt || rng.IntN(p.windowBias) != 0 {
			opKind := limitOpKinds[rng.IntN(len(limitOpKinds))]
			op := &sim.Op{
				ID: nextID, Client: 1 + rng.IntN(limitClientMax-1), Kind: opKind,
				Key: fmt.Sprintf("k%d", 1+rng.IntN(4)), To: rng.IntN(limitNodes),
			}
			nextID++
			if opKind != "get" {
				op.Value = fmt.Sprintf("v%d", 1+rng.IntN(100))
			}
			sched.Events = append(sched.Events, sim.Event{At: t, Op: op})
			continue
		}
		{
			kind := faultKinds[rng.IntN(len(faultKinds))]
			f := &sim.Fault{Kind: kind}
			ok := true
			switch kind {
			case "crash":
				node := rng.IntN(limitNodes)
				if crashed[node] {
					ok = false
				} else {
					crashed[node] = true
					f.Node = node
				}
			case "restart":
				var nodes []int
				for n := 0; n < limitNodes; n++ {
					if crashed[n] {
						nodes = append(nodes, n)
					}
				}
				if len(nodes) == 0 {
					ok = false
				} else {
					n := nodes[rng.IntN(len(nodes))]
					delete(crashed, n)
					f.Node = n
				}
			case "partition":
				a := rng.IntN(limitNodes)
				b := (a + 1 + rng.IntN(limitNodes-1)) % limitNodes
				k := pairKey(a, b)
				if partitioned[k] {
					ok = false
				} else {
					partitioned[k] = true
					f.A, f.B = a, b
				}
			case "heal":
				var links [][2]int
				for k := range partitioned {
					links = append(links, k)
				}
				sort.Slice(links, func(i, j int) bool {
					if links[i][0] != links[j][0] {
						return links[i][0] < links[j][0]
					}
					return links[i][1] < links[j][1]
				})
				if len(links) == 0 {
					ok = false
				} else {
					k := links[rng.IntN(len(links))]
					delete(partitioned, k)
					f.A, f.B = k[0], k[1]
				}
			case "delay", "reorder", "drop", "duplicate":
				a := rng.IntN(limitNodes)
				b := (a + 1 + rng.IntN(limitNodes-1)) % limitNodes
				f.A, f.B = a, b
				if kind == "delay" {
					f.Ticks = int64(1 + rng.IntN(20))
				}
			default:
				ok = false
			}
			if ok {
				sched.Events = append(sched.Events, sim.Event{At: t, Fault: f})
			}
		}
	}

	sort.SliceStable(sched.Events, func(i, j int) bool { return sched.Events[i].At < sched.Events[j].At })
	return sched, nil
}

func weightedKinds(weights map[string]int) []string {
	var out []string
	for kind, w := range weights {
		for i := 0; i < w; i++ {
			out = append(out, kind)
		}
	}
	sort.Strings(out)
	return out
}

func findProfile(name string) generatorProfile {
	for _, p := range generatorProfiles {
		if p.name == name {
			return p
		}
	}
	return generatorProfiles[len(generatorProfiles)-1]
}

func pairKey(a, b int) [2]int {
	if a > b {
		a, b = b, a
	}
	return [2]int{a, b}
}

// generateSuite writes `count` schedules to dir. Held-out uses a
// different seed lineage (large offset) and harsher profile bias.
func generateSuite(dir string, count int, seedBase int64, heldout bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	profiles := []string{"crash", "partition", "delay-reorder", "mixed"}
	for i := 0; i < count; i++ {
		profile := profiles[i%len(profiles)]
		seed := seedBase + int64(i)
		if heldout {
			seed += 1_000_000
			if i%3 == 0 {
				profile = "mixed"
			}
		}
		s, err := generateSchedule(seed, profile)
		if err != nil {
			return err
		}
		raw, err := json.MarshalIndent(s, "", "  ")
		if err != nil {
			return err
		}
		name := fmt.Sprintf("seed-%04d.json", seed)
		if heldout {
			name = fmt.Sprintf("heldout-%04d.json", seed)
		}
		if err := os.WriteFile(filepath.Join(dir, name), append(raw, '\n'), 0o644); err != nil {
			return err
		}
	}
	return nil
}
