package tools

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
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
		if err := (&Placeholder{}).Validate(s, ValidateContext{}); err != nil {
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
	if err := (&Placeholder{}).Validate(s, ValidateContext{}); err == nil {
		t.Fatal("expected get-only schedule to be rejected")
	}

	// Wrong node count.
	s2 := sim.Schedule{Seed: 10, Nodes: 5, Events: s.Events}
	if err := (&Placeholder{}).Validate(s2, ValidateContext{}); err == nil {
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

type Node struct {
	ID int
}

type Cluster struct {
	Nodes []*Node
	data  map[string]string
}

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

func (c *Cluster) Put(key, value string) bool {
	if c.data == nil {
		c.data = make(map[string]string)
	}
	c.data[key] = value
	return true
}

func (c *Cluster) Get(key string) (string, bool) {
	v, ok := c.data[key]
	return v, ok
}

func (c *Cluster) Delete(key string) bool {
	delete(c.data, key)
	return true
}
>>>>>>> END
FILE: store/step.go
<<<<<<< FULL
package store

func (c *Cluster) Step(event Event) []Effect {
	switch event := event.(type) {
	case PutEvent:
		if c.Put(event.Key, event.Value) {
			return []Effect{
				Accept{Node: event.Node, Op: event.Op},
				Ack{Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{Reject{Node: event.Node, Op: event.Op, Reason: "refused"}}
	case GetEvent:
		value, found := c.Get(event.Key)
		return []Effect{Read{Node: event.Node, Op: event.Op, Value: value, Found: found}}
	case DeleteEvent:
		if c.Delete(event.Key) {
			return []Effect{
				Accept{Node: event.Node, Op: event.Op},
				Ack{Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{Reject{Node: event.Node, Op: event.Op, Reason: "refused"}}
	default:
		return nil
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

const refactorBloatStore = `package store

// Node is one replica. Its fields are deliberately empty: agents add
// whatever protocol state the design needs.
type Node struct {
	ID int
}

// Cluster is the replicated store. Nodes is exported read-only by
// convention: nothing outside this package mutates node state directly.
type Cluster struct {
	Nodes []*Node
}

// New creates an n-node cluster.
func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{Nodes: make([]*Node, n)}
	for i := range c.Nodes {
		c.Nodes[i] = &Node{ID: i}
	}
	return c
}

func deadBloat(x int) int {
	if x > 0 {
		return 1
	}
	if x > 1 {
		return 2
	}
	if x > 2 {
		return 3
	}
	return 0
}
`

const refactorCleanStore = `package store

type Node struct {
	ID int
}

type Cluster struct {
	Nodes []*Node
}

func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{Nodes: make([]*Node, n)}
	for i := range c.Nodes {
		c.Nodes[i] = &Node{ID: i}
	}
	return c
}
`

func writeRefactorBase(t *testing.T, root string) string {
	t.Helper()
	dir := t.TempDir()
	files := []string{"api.go", "effect.go", "event.go", "step.go"}
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(root, "store", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "store.go"), []byte(refactorBloatStore), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCascadeRefactorAcceptsBehaviorIdenticalCleanup(t *testing.T) {
	root := repoRoot(t)
	tr := &Placeholder{Root: root}
	storeDir := writeRefactorBase(t, root)
	paths := schedulePaths(t, root)
	if len(paths) > 4 {
		paths = paths[:4]
	}
	p, err := ParsePatch("FILE: store/store.go\n<<<<<<< FULL\n" + refactorCleanStore + ">>>>>>> END\n")
	if err != nil {
		t.Fatalf("parse patch: %v", err)
	}
	out, err := tr.CascadeRefactor(storeDir, paths, p)
	if err != nil {
		t.Fatalf("CascadeRefactor: %v", err)
	}
	if out.RejectionReason != "" || !out.BehaviorIdentical {
		t.Fatalf("refactor rejected: %s: %s (identical=%v)", out.RejectionReason, out.Detail, out.BehaviorIdentical)
	}
	if out.QualityAfter >= out.QualityBefore {
		t.Fatalf("quality %d -> %d, want strict improvement", out.QualityBefore, out.QualityAfter)
	}
}

func TestCascadeRefactorRejectsBehaviorChange(t *testing.T) {
	root := repoRoot(t)
	tr := &Placeholder{Root: root}
	storeDir := writeRefactorBase(t, root)
	paths := schedulePaths(t, root)
	if len(paths) > 4 {
		paths = paths[:4]
	}
	apiRaw, err := os.ReadFile(filepath.Join(root, "store", "api.go"))
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(apiRaw), "Put(key, value string) bool { return false }", "Put(key, value string) bool { return true }", 1)
	if changed == string(apiRaw) {
		t.Fatal("test setup: stub Put not found")
	}
	var keep []string
	for _, line := range strings.Split(changed, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		keep = append(keep, line)
	}
	changed = strings.Join(keep, "\n")
	p, err := ParsePatch("FILE: store/api.go\n<<<<<<< FULL\n" + changed + ">>>>>>> END\n")
	if err != nil {
		t.Fatalf("parse patch: %v", err)
	}
	out, err := tr.CascadeRefactor(storeDir, paths, p)
	if err != nil {
		t.Fatalf("CascadeRefactor: %v", err)
	}
	if out.RejectionReason != "behavior_changed" {
		t.Fatalf("want behavior_changed, got %q (%s)", out.RejectionReason, out.Detail)
	}
}
