package tools

import (
	"path/filepath"
	"sort"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	// tools is agents/tools; repo root is ../..
	root = filepath.Dir(root)
	return root
}

func schedulePaths(t *testing.T, root string) []string {
	t.Helper()
	dir := filepath.Join(root, "agents", "suite", "train")
	matches, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(matches)
	if len(matches) == 0 {
		t.Fatalf("no schedules in %s", dir)
	}
	return matches
}

func TestValidateSeedSchedules(t *testing.T) {
	root := repoRoot(t)
	for _, p := range schedulePaths(t, root) {
		s, err := sim.LoadSchedule(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if err := (&Placeholder{}).Validate(s); err != nil {
			t.Errorf("%s rejected by Validate: %v", p, err)
		}
	}
}

func TestValidateRejectsDegenerate(t *testing.T) {
	// No put + later get in a clean window.
	s := sim.Schedule{
		Seed:  9,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "get", Key: "alpha", To: 0}},
			{At: 20, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 0}},
		},
	}
	if err := (&Placeholder{}).Validate(s); err == nil {
		t.Fatal("expected get-only schedule to be rejected")
	}

	// Wrong node count.
	s2 := sim.Schedule{Seed: 10, Nodes: 5, Events: s.Events}
	if err := (&Placeholder{}).Validate(s2); err == nil {
		t.Fatal("expected nodes != 3 to be rejected")
	}
}

func TestRunSuiteStubFailsLiveness(t *testing.T) {
	root := repoRoot(t)
	tr := &Placeholder{Root: root}
	results, err := tr.RunSuite(filepath.Join(root, "store"), schedulePaths(t, root))
	if err != nil {
		t.Fatalf("RunSuite: %v", err)
	}
	paths := schedulePaths(t, root)
	if len(results) != len(paths) {
		t.Fatalf("got %d results for %d schedules", len(results), len(paths))
	}
	for _, r := range results {
		if r.Pass {
			t.Errorf("%s passed on the stub store", r.Schedule)
		}
		if r.Invariant != "liveness-floor" {
			t.Errorf("%s: invariant = %q, want liveness-floor", r.Schedule, r.Invariant)
		}
	}
}

const sharedMapPatch = `FILE: store/store.go
<<<<<<< FULL
package store

// Node is one replica.
type Node struct {
	ID int
}

// Cluster is the replicated store.
type Cluster struct {
	Nodes []*Node
	data  map[string]string
}

// New creates an n-node cluster.
func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{Nodes: make([]*Node, n), data: make(map[string]string)}
	for i := range c.Nodes {
		c.Nodes[i] = &Node{ID: i}
	}
	return c
}
>>>>>>> END
FILE: store/api.go
<<<<<<< FULL
package store

// Put stores key=value and reports whether the write was acknowledged.
func (c *Cluster) Put(key, value string) bool {
	if c.data == nil {
		c.data = make(map[string]string)
	}
	c.data[key] = value
	return true
}

// Get returns the value for key and whether it was found.
func (c *Cluster) Get(key string) (string, bool) {
	v, ok := c.data[key]
	return v, ok
}

// Delete removes the key and reports whether the delete was acknowledged.
func (c *Cluster) Delete(key string) bool {
	delete(c.data, key)
	return true
}
>>>>>>> END
FILE: store/step.go
<<<<<<< FULL
package store

// Step advances the store by one event and returns the effects it emitted.
func (c *Cluster) Step(event Event) []Effect {
	switch event.Kind {
	case "put":
		if c.Put(event.Key, event.Value) {
			return []Effect{
				{Kind: "accept", Node: event.Node, Op: event.Op},
				{Kind: "ack", Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{{Kind: "reject", Node: event.Node, Op: event.Op, Reason: "refused"}}
	case "get":
		value, found := c.Get(event.Key)
		return []Effect{{Kind: "read", Node: event.Node, Op: event.Op, Value: value, Found: found}}
	case "delete":
		if c.Delete(event.Key) {
			return []Effect{
				{Kind: "accept", Node: event.Node, Op: event.Op},
				{Kind: "ack", Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{{Kind: "reject", Node: event.Node, Op: event.Op, Reason: "refused"}}
	default:
		return []Effect{{Kind: "reject", Node: event.Node, Op: event.Op, Reason: "unknown op"}}
	}
}
>>>>>>> END
`

func TestCascadeAcceptsImprovingPatch(t *testing.T) {
	root := repoRoot(t)
	tr := &Placeholder{Root: root}
	paths := schedulePaths(t, root)
	p, err := ParsePatch(sharedMapPatch)
	if err != nil {
		t.Fatalf("parse patch: %v", err)
	}
	out, err := tr.Cascade(filepath.Join(root, "store"), paths, paths, p)
	if err != nil {
		t.Fatalf("Cascade: %v", err)
	}
	if !out.ApplyOK || !out.CompileOK {
		t.Fatalf("cascade failed early: %+v", out)
	}
	if out.SuitePassed != len(paths) {
		t.Fatalf("suite passed = %d/%d (%s)", out.SuitePassed, len(paths), out.Detail)
	}
}
