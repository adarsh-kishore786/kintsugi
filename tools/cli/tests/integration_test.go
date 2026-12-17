package cli_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
)

// repoRoot returns the repository root from this test file's location.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test source")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

// integrationRoot copies the minimal Go module needed by the CLI (main.go,
// sim/, store/, tools/) into a fresh git repository. The loop and patch
// commands build and score real candidates there without touching the
// developer checkout.
func integrationRoot(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	dst := t.TempDir()

	copyIntegrationFile(t, filepath.Join(root, "main.go"), filepath.Join(dst, "main.go"))
	copyIntegrationDir(t, filepath.Join(root, "sim"), filepath.Join(dst, "sim"))
	copyIntegrationDir(t, filepath.Join(root, "store"), filepath.Join(dst, "store"))
	copyIntegrationDir(t, filepath.Join(root, "tools"), filepath.Join(dst, "tools"))

	modRaw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	var module, goVersion string
	for _, line := range strings.Split(string(modRaw), "\n") {
		if strings.HasPrefix(line, "module ") {
			module = strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
		if strings.HasPrefix(line, "go ") {
			goVersion = strings.TrimSpace(strings.TrimPrefix(line, "go "))
		}
	}
	if module == "" || goVersion == "" {
		t.Fatalf("cannot parse module/go version from %s", string(modRaw))
	}
	if err := os.WriteFile(filepath.Join(dst, "go.mod"), []byte(fmt.Sprintf("module %s\n\ngo %s\n", module, goVersion)), 0o600); err != nil {
		t.Fatal(err)
	}

	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", dst}, args...)
		cmd := exec.Command("git", args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	git("init")
	git("add", ".")
	git("-c", "user.email=test@example.invalid", "-c", "user.name=Kintsugi Test", "commit", "-m", "integration baseline")
	return dst
}

func copyIntegrationFile(t *testing.T, src, dst string) {
	t.Helper()
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func copyIntegrationDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			copyIntegrationDir(t, s, d)
			continue
		}
		copyIntegrationFile(t, s, d)
	}
}

func integrationSchedule() sim.Schedule {
	return sim.Schedule{
		Seed:  123,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 12, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}
}

func writeIntegrationSchedule(t *testing.T, root, name string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "suites", "train"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.MarshalIndent(integrationSchedule(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "suites", "train", name)
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const passingStorePatch = `FILE: store/store.go
<<<<<<< FULL
package store

// Node is one replica.
type Node struct {
	ID int
}

// Cluster is the replicated store under test.
type Cluster struct {
	Nodes []*Node
	data  map[string]string
}

// New creates an n-node cluster.
func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{
		Nodes: make([]*Node, n),
		data:  make(map[string]string),
	}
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
	value, found := c.data[key]
	return value, found
}

// Delete removes key and reports whether the delete was acknowledged.
func (c *Cluster) Delete(key string) bool {
	if c.data == nil {
		c.data = make(map[string]string)
	}
	delete(c.data, key)
	return true
}
>>>>>>> END

FILE: store/step.go
<<<<<<< FULL
package store

// Step advances the store by one event and returns its effects.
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
	case RestartEvent:
		return nil
	case DeliverEvent:
		return []Effect{Reject{Node: event.Node, Op: event.Op, Reason: "unknown op"}}
	default:
		return nil
	}
}
>>>>>>> END
`

func TestPatchEndToEndIntegration(t *testing.T) {
	root := integrationRoot(t)
	t.Chdir(root)
	writeIntegrationSchedule(t, root, "schedule.json")
	diffPath := filepath.Join(root, "candidate.diff")
	if err := os.WriteFile(diffPath, []byte(passingStorePatch), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, "orchestrate", "patch", "--diff", diffPath, "--suite", "train", "--json")
	if code != 0 {
		t.Fatalf("patch exit = %d, stderr = %s\nstdout = %s", code, stderr, stdout)
	}
	var result orchestrate.PatchResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("patch output = %s: %v", stdout, err)
	}
	if !result.ApplyOK || !result.CompileOK || result.RejectionReason != "" {
		t.Fatalf("patch result = %+v", result)
	}
	if result.Total != 1 || result.Passed != 1 || result.BaselinePassed != 0 {
		t.Fatalf("patch suite counts = %+v", result)
	}
	if len(result.Regressions) != 0 || len(result.Improved) != 1 {
		t.Fatalf("patch regressions/improved = %+v", result)
	}
	if len(result.PerVerdict) != 1 || result.PerVerdict["pass"] != 1 {
		t.Fatalf("per-verdict = %+v", result.PerVerdict)
	}

	// patch never merges: the repo store stays at the stub floor.
	api, err := os.ReadFile(filepath.Join(root, "store", "api.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(api), "return false") {
		t.Fatalf("patch merged into store/ unexpectedly:\n%s", api)
	}
	recordPath := filepath.Join(root, "agents", "results", "patches.jsonl")
	raw, err := os.ReadFile(recordPath)
	if err != nil || len(raw) == 0 {
		t.Fatalf("patch record missing: %v", err)
	}
	if !strings.Contains(string(raw), result.DiffHash) {
		t.Fatalf("patch record does not contain diff hash %s:\n%s", result.DiffHash, raw)
	}
}

func TestLoopEndToEndIntegration(t *testing.T) {
	root := integrationRoot(t)
	t.Chdir(root)
	writeIntegrationSchedule(t, root, "schedule.json")
	patchDir := filepath.Join(root, "proposals", "patches")
	if err := os.MkdirAll(patchDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(patchDir, "candidate.diff"), []byte(passingStorePatch), 0o600); err != nil {
		t.Fatal(err)
	}
	badDiff := "FILE: store/api.go\n<<<<<<< SEARCH\n// Put stores key=value and reports whether the write was acknowledged.\n=======\n// Put stores key=value (comment-only, still stub).\n>>>>>>> REPLACE\n"
	if err := os.WriteFile(filepath.Join(patchDir, "z-bad.diff"), []byte(badDiff), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, "orchestrate", "loop", "--budget", "2", "--admission", "frozen", "--heal-concurrency", "2", "--json")
	if code != 0 {
		t.Fatalf("loop exit = %d, stderr = %s\nstdout = %s", code, stderr, stdout)
	}
	var result orchestrate.LoopResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("loop output = %s: %v", stdout, err)
	}
	if !result.Merged || len(result.Generations) != 2 {
		t.Fatalf("loop result = %+v", result)
	}
	gen1 := result.Generations[0]
	gen2 := result.Generations[1]
	if !gen1.PatchAccepted || gen1.PatchDiffHash == "" || gen1.Failures != 1 || gen1.PassedAfter != 1 {
		t.Fatalf("generation 1 = %+v", gen1)
	}
	if gen1.PatchesScored != 2 {
		t.Fatalf("generation 1 scored %d patches, want 2", gen1.PatchesScored)
	}
	if gen2.PatchAccepted || gen2.Failures != 0 || gen2.StopReason != "suite passed" {
		t.Fatalf("generation 2 = %+v", gen2)
	}
	api, err := os.ReadFile(filepath.Join(root, "store", "api.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(api), "c.data[key] = value") {
		t.Fatalf("loop did not merge the winning patch:\n%s", api)
	}
	generationsPath := filepath.Join(root, "agents", "results", "generations.jsonl")
	generations, err := os.ReadFile(generationsPath)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(strings.TrimSpace(string(generations)), "\n") + 1; lines != 2 {
		t.Fatalf("generation records = %d, want 2:\n%s", lines, generations)
	}
}

func TestVerifyRunAdmitFeedbackStoredRunsIntegration(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	schedulePath := filepath.Join(root, "schedule.json")
	rawSchedule, err := json.MarshalIndent(integrationSchedule(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(schedulePath, append(rawSchedule, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, "verify", "run", "--schedule", schedulePath, "--json")
	if code != 0 {
		t.Fatalf("verify run exit = %d, stderr = %s", code, stderr)
	}
	var verdict struct {
		Pass bool `json:"pass"`
	}
	if err := json.Unmarshal([]byte(stdout), &verdict); err != nil {
		t.Fatalf("verify run output = %s: %v", stdout, err)
	}

	scheduleHash, err := attack.ContentHash(integrationSchedule())
	if err != nil {
		t.Fatal(err)
	}
	storeHash, err := orchestrate.StoreHash(".")
	if err != nil {
		t.Fatal(err)
	}
	runDir := orchestrate.RunDir(".", scheduleHash, storeHash)
	tracePath := filepath.Join(runDir, "trace.jsonl")
	trace, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatalf("stored trace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(runDir, "verdict.json")); err != nil {
		t.Fatal(err)
	}
	var meta struct {
		WallTime string `json:"wall_time"`
		WallMs   int64  `json:"wall_ms"`
	}
	if raw, err := os.ReadFile(filepath.Join(runDir, "meta.json")); err != nil {
		t.Fatal(err)
	} else if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}

	// Re-running is idempotent: same schedule + same store keeps one trace.
	code, _, stderr = runCLI(t, "verify", "run", "--schedule", schedulePath, "--json")
	if code != 0 {
		t.Fatalf("idempotent verify run exit = %d, stderr = %s", code, stderr)
	}
	again, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(trace) {
		t.Fatal("stored trace changed on rerun")
	}

	// Admit the same schedule through the door, then ask feedback for it.
	proposalDir := filepath.Join(root, "proposals")
	if err := os.MkdirAll(proposalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	scheduleRaw, err := os.ReadFile(schedulePath)
	if err != nil {
		t.Fatal(err)
	}
	proposal := `{"attempt_id":"i1","mode":"integration","schedule":` + string(scheduleRaw) + `}`
	if err := os.WriteFile(filepath.Join(proposalDir, "p.json"), []byte(proposal), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = runCLI(t, "orchestrate", "admit", "--proposals", proposalDir, "--generation", "1", "--json")
	if code != 0 {
		t.Fatalf("admit exit = %d, stderr = %s", code, stderr)
	}
	code, stdout, stderr = runCLI(t, "orchestrate", "feedback", "--generation", "1", "--json")
	if code != 0 {
		t.Fatalf("feedback exit = %d, stderr = %s", code, stderr)
	}
	var records []orchestrate.FeedbackRecord
	if err := json.Unmarshal([]byte(stdout), &records); err != nil || len(records) != 1 {
		t.Fatalf("feedback output = %s, err = %v", stdout, err)
	}
	if records[0].Hash != scheduleHash {
		t.Fatalf("feedback hash = %s, want %s", records[0].Hash, scheduleHash)
	}
	if records[0].WallTime != meta.WallTime || records[0].WallMs != meta.WallMs {
		t.Fatalf("feedback telemetry = %s/%d, want stored %s/%d",
			records[0].WallTime, records[0].WallMs, meta.WallTime, meta.WallMs)
	}
}

func TestVerifyRunRefusesConflictingStoredTrace(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	schedulePath := writeIntegrationSchedule(t, root, "schedule.json")

	code, _, stderr := runCLI(t, "verify", "run", "--schedule", schedulePath, "--json")
	if code != 0 {
		t.Fatalf("first verify run exit = %d, stderr = %s", code, stderr)
	}
	scheduleHash, err := attack.ContentHash(integrationSchedule())
	if err != nil {
		t.Fatal(err)
	}
	storeHash, err := orchestrate.StoreHash(".")
	if err != nil {
		t.Fatal(err)
	}
	tracePath := filepath.Join(orchestrate.RunDir(".", scheduleHash, storeHash), "trace.jsonl")
	if err := os.WriteFile(tracePath, []byte(`{"at":0,"kind":"accept","node":0,"op":1}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = runCLI(t, "verify", "run", "--schedule", schedulePath, "--json")
	if code != 2 {
		t.Fatalf("conflicting stored trace exit = %d, want 2 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stderr, "refusing to overwrite") {
		t.Fatalf("stderr = %q, want overwrite refusal", stderr)
	}
}
