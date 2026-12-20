package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/tools"
)

func repoRootFromAgents(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func copyRec(t *testing.T, src, dst string) {
	t.Helper()
	info, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		raw, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		copyRec(t, filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()))
	}
}

func runGitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// setupTempRepo creates a throwaway git repo containing the pieces the
// harness needs (go.mod, sim, store, tools/verify, tools/attack, agents/infra/eval, seed suite).
func setupTempRepo(t *testing.T) string {
	t.Helper()
	srcRoot := repoRootFromAgents(t)
	root := t.TempDir()
	for _, rel := range []string{
		"go.mod", "sim", "store", "tools/verify", "tools/attack",
		"agents/infra/fingerprint", "agents/infra/quality", "agents/infra/eval", "suites/train",
	} {
		copyRec(t, filepath.Join(srcRoot, filepath.FromSlash(rel)), filepath.Join(root, filepath.FromSlash(rel)))
	}
	// Temp repos start with the 3 anchor seed schedules only.
	if entries, _ := os.ReadDir(filepath.Join(root, "suites", "train")); len(entries) > 0 {
		for _, e := range entries {
			n := e.Name()
			if n == "seed-001.json" || n == "seed-002.json" || n == "seed-003.json" {
				continue
			}
			_ = os.Remove(filepath.Join(root, "suites", "train", n))
		}
	}
	runGitT(t, root, "init", "-b", "main")
	runGitT(t, root, "config", "user.email", "test@example.com")
	runGitT(t, root, "config", "user.name", "Test")
	runGitT(t, root, "add", "-A")
	runGitT(t, root, "commit", "-m", "init")
	return root
}

func fakeNexus(t *testing.T, handler func(req map[string]any) map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		resp := handler(req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func fakeToolCallResponse(name, args string) map[string]any {
	return map[string]any{
		"model": "fake-model-heal",
		"choices": []any{map[string]any{
			"finish_reason": "tool_calls",
			"message": map[string]any{
				"role":    "assistant",
				"content": nil,
				"tool_calls": []any{map[string]any{
					"id":   "call_1",
					"type": "function",
					"function": map[string]any{
						"name":      name,
						"arguments": args,
					},
				}},
			},
		}},
		"usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 7, "cost": 0.0001},
	}
}

func fakeContentResponse(model, content string) map[string]any {
	return map[string]any{
		"model": model,
		"choices": []any{map[string]any{
			"finish_reason": "stop",
			"message":       map[string]any{"role": "assistant", "content": content},
		}},
		"usage": map[string]any{"prompt_tokens": 20, "completion_tokens": 30, "cost": 0.0002},
	}
}

func isHealRequest(req map[string]any) bool {
	msgs, _ := req["messages"].([]any)
	if len(msgs) == 0 {
		return false
	}
	m0, ok := msgs[0].(map[string]any)
	if !ok || m0["role"] != "system" {
		return false
	}
	sys, _ := m0["content"].(string)
	return strings.Contains(sys, "heal agent")
}

func sawToolMessage(req map[string]any) bool {
	msgs, _ := req["messages"].([]any)
	for _, m := range msgs {
		mm, ok := m.(map[string]any)
		if ok && mm["role"] == "tool" {
			return true
		}
	}
	return false
}

const testSharedMapPatch = `FILE: store/store.go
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

func TestBranchWorktreeFlow(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Temp repos start with the 3 anchor seed schedules only.
	if entries, _ := os.ReadDir(filepath.Join(root, "suites", "train")); len(entries) > 0 {
		for _, e := range entries {
			n := e.Name()
			if n == "seed-001.json" || n == "seed-002.json" || n == "seed-003.json" {
				continue
			}
			_ = os.Remove(filepath.Join(root, "suites", "train", n))
		}
	}
	runGitT(t, root, "init", "-b", "main")
	runGitT(t, root, "config", "user.email", "test@example.com")
	runGitT(t, root, "config", "user.name", "Test")
	runGitT(t, root, "add", "-A")
	runGitT(t, root, "commit", "-m", "init")

	if b, g, err := latestGenBranch(root, "kintsugi/gen"); err != nil || b != "" || g != 0 {
		t.Fatalf("latestGenBranch empty = (%q,%d,%v)", b, g, err)
	}

	bi, err := createCycleWorktree(root, "kintsugi/gen", "main", 1)
	if err != nil {
		t.Fatalf("create gen-001: %v", err)
	}
	if bi.Branch != "kintsugi/gen-001" {
		t.Fatalf("branch = %q", bi.Branch)
	}
	if _, err := os.Stat(filepath.Join(bi.Worktree, "f.txt")); err != nil {
		t.Fatalf("worktree missing file: %v", err)
	}

	// Commit a store change on the cycle branch.
	if err := os.MkdirAll(filepath.Join(bi.Worktree, "store"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bi.Worktree, "store", "x.go"), []byte("package store\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sha, err := commitStore(bi, "heal-g1-m1", "liveness-floor", 3, 3)
	if err != nil {
		t.Fatalf("commitStore: %v", err)
	}
	if sha == "" {
		t.Fatal("empty commit sha")
	}

	b, g, err := latestGenBranch(root, "kintsugi/gen")
	if err != nil || b != "kintsugi/gen-001" || g != 1 {
		t.Fatalf("latestGenBranch = (%q,%d,%v)", b, g, err)
	}

	// Failed cycle cleanup removes the worktree and the branch.
	bi2, err := createCycleWorktree(root, "kintsugi/gen", "kintsugi/gen-001", 2)
	if err != nil {
		t.Fatalf("create gen-002: %v", err)
	}
	if err := cleanupFailedCycle(bi2); err != nil {
		t.Fatalf("cleanupFailedCycle: %v", err)
	}
	if _, err := os.Stat(bi2.Worktree); !os.IsNotExist(err) {
		t.Fatalf("worktree still exists after cleanup")
	}
	if b, g, _ := latestGenBranch(root, "kintsugi/gen"); b != "kintsugi/gen-001" || g != 1 {
		t.Fatalf("latest branch after cleanup = (%q,%d)", b, g)
	}
}

func TestRunCycleWithFakeNexus(t *testing.T) {
	root := setupTempRepo(t)
	var mu sync.Mutex
	sawBudget := false
	srv := fakeNexus(t, func(req map[string]any) map[string]any {
		if !sawToolMessage(req) {
			return fakeToolCallResponse("replay", `{"schedule":"seed-001.json"}`)
		}
		raw, _ := json.Marshal(req)
		if strings.Contains(string(raw), "budget:") {
			mu.Lock()
			sawBudget = true
			mu.Unlock()
		}
		return fakeContentResponse("fake-model-heal", testSharedMapPatch)
	})
	t.Setenv("NEXUS_BASE_URL", srv.URL)
	t.Setenv("FIREWORKS_API_KEY", "test-key")

	cfg := runConfig{
		root:          root,
		suiteDir:      filepath.Join(root, "suites", "train"),
		resultsDir:    filepath.Join(root, "agents", "results"),
		cycles:        1,
		attack:        false,
		attackFanout:  0,
		maxPatches:    4,
		maxModelCalls: 4,
		maxTokens:     1000,
		temperature:   -1,
		branchPrefix:  "kintsugi/gen",
		baseBranch:    "main",
	}
	if err := runCycles(cfg); err != nil {
		t.Fatalf("runCycles: %v", err)
	}
	mu.Lock()
	gotBudget := sawBudget
	mu.Unlock()
	if !gotBudget {
		t.Fatalf("tool response did not carry a budget note")
	}

	// Branch created and worktree kept.
	if b, g, _ := latestGenBranch(root, "kintsugi/gen"); b != "kintsugi/gen-001" || g != 1 {
		t.Fatalf("latest branch = (%q,%d), want kintsugi/gen-001", b, g)
	}
	wtStore := filepath.Join(root, "agents", "workspaces", "kintsugi-gen-001", "store", "api.go")
	raw, err := os.ReadFile(wtStore)
	if err != nil {
		t.Fatalf("worktree store: %v", err)
	}
	if !strings.Contains(string(raw), "c.data[key] = value") {
		t.Fatalf("accepted patch not in worktree store:\n%s", raw)
	}
	// Main checkout store stays the stub floor.
	mainStore, _ := os.ReadFile(filepath.Join(root, "store", "api.go"))
	if !strings.Contains(string(mainStore), "return false") {
		t.Fatalf("main store was modified: %s", mainStore)
	}

	// Cycle + attempt logs written.
	cycleRaw, err := os.ReadFile(filepath.Join(cfg.resultsDir, "cycles.jsonl"))
	if err != nil {
		t.Fatalf("cycles.jsonl: %v", err)
	}
	var c cycleRecord
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(cycleRaw))), &c); err != nil {
		t.Fatalf("cycle record: %v", err)
	}
	if !c.HealAccepted || c.PassedAfter != 3 || c.Cycle != 1 || c.Branch != "kintsugi/gen-001" {
		t.Fatalf("unexpected cycle record: %+v", c)
	}
	attemptsRaw, err := os.ReadFile(filepath.Join(cfg.resultsDir, "attempts.jsonl"))
	if err != nil {
		t.Fatalf("attempts.jsonl: %v", err)
	}
	if !strings.Contains(string(attemptsRaw), `"kind":"tool"`) || !strings.Contains(string(attemptsRaw), `"accepted":true`) {
		t.Fatalf("attempts log missing tool/accepted rows:\n%s", attemptsRaw)
	}
}

func TestAttackFanoutRejectsLivenessVerdict(t *testing.T) {
	root := setupTempRepo(t)
	proposalFor := func(i int) string {
		return fmt.Sprintf(`{"hypothesis":"stub rejects every write","targeted_invariant":"no-lost-acknowledged-write","schedule":{"seed":%d,"nodes":3,"events":[{"at":0,"op":{"id":1,"client":1,"kind":"put","key":"k%d","value":"v1","to":0}},{"at":20,"op":{"id":2,"client":1,"kind":"get","key":"k%d","to":0}}]}}`, 7+i, i+1, i+1)
	}
	var mu sync.Mutex
	next := 0
	srv := fakeNexus(t, func(req map[string]any) map[string]any {
		mu.Lock()
		i := next
		next++
		mu.Unlock()
		return fakeContentResponse("fake-model-attack", proposalFor(i))
	})
	t.Setenv("NEXUS_BASE_URL", srv.URL)
	t.Setenv("FIREWORKS_API_KEY", "test-key")
	client, err := newNexusClient()
	if err != nil {
		t.Fatal(err)
	}
	tr := &tools.InfraTools{Root: root}
	suiteDir := filepath.Join(root, "suites", "train")
	resultsDir := filepath.Join(root, "agents", "results")
	out := runAttackFanout(context.Background(), attackConfig{
		Tools:       tr,
		Client:      client,
		ResultsDir:  resultsDir,
		SuiteDir:    suiteDir,
		NearMissDir: filepath.Join(root, "suites", "nearmiss"),
		StoreDir:    filepath.Join(root, "store"),
		Branch:      "kintsugi/gen-001",
		Cycle:       1,
		Fanout:      2,
		MaxTokens:   1000,
		Temperature: -1,
		NextSeq:     1,
	})
	if len(out.Admitted) != 0 {
		t.Fatalf("admitted = %d, want 0 (liveness verdicts are not attackable); records=%+v", len(out.Admitted), out.Records)
	}
	if len(out.AdmittedFiles) != 0 {
		t.Fatalf("admitted files = %v, want none", out.AdmittedFiles)
	}
	rejected := 0
	for _, rec := range out.Records {
		if rec.Kind != "attack" {
			t.Fatalf("unexpected record kind: %+v", rec)
		}
		if rec.Rejection == "liveness_floor" {
			rejected++
		}
	}
	if rejected == 0 {
		t.Fatalf("no liveness_floor rejection recorded: %+v", out.Records)
	}
}

func TestResetDemoState(t *testing.T) {
	root := setupTempRepo(t)
	suiteDir := filepath.Join(root, "suites", "train")
	resultsDir := filepath.Join(root, "agents", "results")
	nearDir := filepath.Join(root, "suites", "nearmiss")

	bi, err := createCycleWorktree(root, "kintsugi/gen", "main", 1)
	if err != nil {
		t.Fatalf("create worktree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(suiteDir, "attack-001.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(resultsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resultsDir, "attempts.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nearDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nearDir, "attack-002.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := resetDemoState(root, suiteDir, resultsDir, "kintsugi/gen"); err != nil {
		t.Fatalf("resetDemoState: %v", err)
	}
	if b, g, _ := latestGenBranch(root, "kintsugi/gen"); b != "" || g != 0 {
		t.Fatalf("branch survived reset: %q %d", b, g)
	}
	if _, err := os.Stat(bi.Worktree); !os.IsNotExist(err) {
		t.Fatalf("worktree survived reset")
	}
	if _, err := os.Stat(filepath.Join(suiteDir, "attack-001.json")); !os.IsNotExist(err) {
		t.Fatalf("attack schedule survived reset")
	}
	if entries, _ := os.ReadDir(resultsDir); len(entries) != 0 {
		t.Fatalf("results not cleaned: %v", entries)
	}
	if _, err := os.Stat(nearDir); !os.IsNotExist(err) {
		t.Fatalf("nearmiss dir survived reset")
	}
}

func TestScaleArmWithFakeNexus(t *testing.T) {
	root := setupTempRepo(t)
	proposal := `{"hypothesis":"stub rejects every write","targeted_invariant":"no-lost-acknowledged-write","schedule":{"seed":7,"nodes":3,"events":[{"at":0,"op":{"id":1,"client":1,"kind":"put","key":"k1","value":"v1","to":0}},{"at":20,"op":{"id":2,"client":1,"kind":"get","key":"k1","to":0}}]}}`
	srv := fakeNexus(t, func(req map[string]any) map[string]any {
		if isHealRequest(req) {
			if !sawToolMessage(req) {
				return fakeToolCallResponse("replay", `{"schedule":"seed-001.json"}`)
			}
			return fakeContentResponse("fake-model-heal", testSharedMapPatch)
		}
		return fakeContentResponse("fake-model-attack", proposal)
	})
	t.Setenv("NEXUS_BASE_URL", srv.URL)
	t.Setenv("FIREWORKS_API_KEY", "test-key")

	args := []string{
		"-root", root,
		"-suite", filepath.Join(root, "suites", "train"),
		"-results", filepath.Join(root, "agents", "results"),
		"-fanouts", "1",
		"-wall", "1ms",
		"-max-tokens", "1000",
		"-heal-patches", "4",
		"-heal-llm-calls", "4",
		"-max-cycles", "2",
	}
	if err := runScale(args); err != nil {
		t.Fatalf("runScale: %v", err)
	}
	summary, err := os.ReadFile(filepath.Join(root, "agents", "results", "scale", "summary.jsonl"))
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	var row scaleArmResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(summary))), &row); err != nil {
		t.Fatalf("summary row: %v", err)
	}
	if row.Fanout != 1 || row.Cycles != 1 || row.AcceptedFixes != 1 || row.Admitted != 0 || row.FinalPassed != 3 || row.FinalTotal != 3 {
		t.Fatalf("unexpected scale row: %+v", row)
	}
	armRoot := filepath.Join(root, "agents", "results", "scale", "c1", "repo")
	if b, g, _ := latestGenBranch(armRoot, "scale-c1"); b != "scale-c1-001" || g != 1 {
		t.Fatalf("arm branch = (%q,%d)", b, g)
	}
	if _, err := os.Stat(filepath.Join(armRoot, "agents", "workspaces", "scale-c1-001", "store", "api.go")); err != nil {
		t.Fatalf("arm worktree missing: %v", err)
	}
}

const testRefactorPatch = `FILE: store/step.go
<<<<<<< FULL
package store

func (c *Cluster) Step(event Event) []Effect {
	switch event := event.(type) {
	case PutEvent:
		return mutation(event.Node, event.Op, c.Put(event.Key, event.Value))
	case GetEvent:
		value, found := c.Get(event.Key)
		return []Effect{Read{Node: event.Node, Op: event.Op, Value: value, Found: found}}
	case DeleteEvent:
		return mutation(event.Node, event.Op, c.Delete(event.Key))
	default:
		return nil
	}
}

func mutation(node, op int, ok bool) []Effect {
	if ok {
		return []Effect{Accept{Node: node, Op: op}, Ack{Node: node, Op: op}}
	}
	return []Effect{Reject{Node: node, Op: op, Reason: "refused"}}
}
>>>>>>> END
`

func TestRefactorGenerationWithFakeNexus(t *testing.T) {
	root := setupTempRepo(t)
	srv := fakeNexus(t, func(req map[string]any) map[string]any {
		raw, _ := json.Marshal(req)
		if strings.Contains(string(raw), "REFACTOR GENERATION") {
			return fakeContentResponse("fake-model-heal", testRefactorPatch)
		}
		if !sawToolMessage(req) {
			return fakeToolCallResponse("replay", `{"schedule":"seed-001.json"}`)
		}
		return fakeContentResponse("fake-model-heal", testSharedMapPatch)
	})
	t.Setenv("NEXUS_BASE_URL", srv.URL)
	t.Setenv("FIREWORKS_API_KEY", "test-key")

	cfg := runConfig{
		root:          root,
		suiteDir:      filepath.Join(root, "suites", "train"),
		resultsDir:    filepath.Join(root, "agents", "results"),
		cycles:        2,
		attack:        false,
		attackFanout:  0,
		maxPatches:    4,
		maxModelCalls: 4,
		maxTokens:     1000,
		temperature:   -1,
		branchPrefix:  "kintsugi/gen",
		baseBranch:    "main",
		refactorEvery: 2,
	}
	if err := runCycles(cfg); err != nil {
		t.Fatalf("runCycles: %v", err)
	}
	if b, g, _ := latestGenBranch(root, "kintsugi/gen"); b != "kintsugi/gen-002" || g != 2 {
		t.Fatalf("latest branch = (%q,%d), want kintsugi/gen-002", b, g)
	}
	stepRaw, err := os.ReadFile(filepath.Join(root, "agents", "workspaces", "kintsugi-gen-002", "store", "step.go"))
	if err != nil {
		t.Fatalf("worktree step.go: %v", err)
	}
	if !strings.Contains(string(stepRaw), "func mutation(") {
		t.Fatalf("refactor patch not committed:\n%s", stepRaw)
	}
	raw, err := os.ReadFile(filepath.Join(cfg.resultsDir, "cycles.jsonl"))
	if err != nil {
		t.Fatalf("cycles.jsonl: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 cycle records, got %d:\n%s", len(lines), raw)
	}
	var c cycleRecord
	if err := json.Unmarshal([]byte(lines[1]), &c); err != nil {
		t.Fatalf("cycle record: %v", err)
	}
	if !c.Refactor || !c.HealAccepted || c.PassedAfter != 3 {
		t.Fatalf("unexpected refactor cycle record: %+v", c)
	}
}
