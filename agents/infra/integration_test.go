package infra

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestEntrypointEndToEndSanity exercises the complete backend flow through
// the root entrypoint flags (--agents / --loops) against a fake Nexus server:
//
//	cycle 1: baseline suite -> 2 attack agents admitted -> heal patch
//	         cascade accepted -> committed on kintsugi/gen-001
//	cycle 2: green suite -> 2 attack near-misses -> no heal -> gen-002 cleaned up
//
// It also checks the admission manifest, worktree/main-store separation,
// telemetry logs, novelty ledger, archive, and report generation.
func TestEntrypointEndToEndSanity(t *testing.T) {
	root := setupTempRepo(t)
	suiteDir := filepath.Join(root, "suites", "train")
	resultsDir := filepath.Join(root, "agents", "results")
	manifestPath := filepath.Join(root, "suites", "manifest.jsonl")

	var mu sync.Mutex
	attackSeq := 0
	srv := fakeNexus(t, func(req map[string]any) map[string]any {
		if isHealRequest(req) {
			if !sawToolMessage(req) {
				return fakeToolCallResponse("replay", `{"schedule":"seed-001.json"}`)
			}
			return fakeContentResponse("fake-model-heal", testSharedMapPatch)
		}
		mu.Lock()
		attackSeq++
		i := attackSeq
		mu.Unlock()
		proposal := fmt.Sprintf(
			`{"hypothesis":"stub rejects every write","targeted_invariant":"liveness-floor","schedule":{"seed":%d,"nodes":3,"events":[{"at":0,"op":{"id":1,"client":1,"kind":"put","key":"k%d","value":"v1","to":0}},{"at":20,"op":{"id":2,"client":1,"kind":"get","key":"k%d","to":0}}]}}`,
			100+i, i, i,
		)
		return fakeContentResponse("fake-model-attack", proposal)
	})
	t.Setenv("NEXUS_BASE_URL", srv.URL)
	t.Setenv("FIREWORKS_API_KEY", "test-key")

	args := []string{
		"--root", root,
		"--agents", "2",
		"--loops", "2",
		"--heal-patches", "2",
		"--heal-llm-calls", "4",
		"--max-tokens", "1000",
		"--spend-cap", "0",
		"--plateau", "0",
		"--max-errors", "0",
		"--refactor-every", "0",
	}
	if err := Main(args); err != nil {
		t.Fatalf("Main: %v", err)
	}

	// Branch/worktree lifecycle: gen-001 accepted and kept; gen-002 rejected
	// (no failures to heal) and cleaned up.
	if b, g, err := latestGenBranch(root, "kintsugi/gen"); err != nil || b != "kintsugi/gen-001" || g != 1 {
		t.Fatalf("latest branch = (%q,%d,%v), want kintsugi/gen-001", b, g, err)
	}
	if out, _ := runGit(root, "branch", "--list", "kintsugi/gen-002"); strings.TrimSpace(out) != "" {
		t.Fatalf("rejected gen-002 branch still exists: %q", out)
	}
	if _, err := os.Stat(filepath.Join(root, "agents", "workspaces", "kintsugi-gen-002")); !os.IsNotExist(err) {
		t.Fatalf("rejected gen-002 worktree still exists")
	}
	wtAPI, err := os.ReadFile(filepath.Join(root, "agents", "workspaces", "kintsugi-gen-001", "store", "api.go"))
	if err != nil {
		t.Fatalf("gen-001 worktree store: %v", err)
	}
	if !strings.Contains(string(wtAPI), "c.data[key] = value") {
		t.Fatalf("accepted patch not present in gen-001 worktree:\n%s", wtAPI)
	}
	mainAPI, err := os.ReadFile(filepath.Join(root, "store", "api.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mainAPI), "return false") {
		t.Fatalf("main checkout store was modified:\n%s", mainAPI)
	}

	// Admission door: exactly the 2 cycle-1 attacks were admitted, with
	// content-hash files, manifest lines, and proposal provenance.
	manifestRaw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	manifestLines := strings.Split(strings.TrimSpace(string(manifestRaw)), "\n")
	if len(manifestLines) != 2 {
		t.Fatalf("manifest lines = %d, want 2:\n%s", len(manifestLines), manifestRaw)
	}
	seenHashes := map[string]bool{}
	for _, line := range manifestLines {
		var entry struct {
			Hash       string         `json:"hash"`
			Generation int            `json:"generation"`
			Provenance map[string]any `json:"provenance"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("manifest line %q: %v", line, err)
		}
		if entry.Generation != 1 || entry.Hash == "" {
			t.Fatalf("unexpected manifest entry: %+v", entry)
		}
		if entry.Provenance["attempt_id"] == nil || entry.Provenance["mode"] == nil {
			t.Fatalf("manifest entry missing provenance: %+v", entry)
		}
		if seenHashes[entry.Hash] {
			t.Fatalf("duplicate manifest hash %s", entry.Hash)
		}
		seenHashes[entry.Hash] = true
		if _, err := os.Stat(filepath.Join(suiteDir, entry.Hash+".json")); err != nil {
			t.Fatalf("admitted schedule missing: %v", err)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(root, "proposals")); err != nil || len(entries) != 2 {
		t.Fatalf("proposals dir entries = %d, err = %v, want 2", len(entries), err)
	}
	entries, err := os.ReadDir(suiteDir)
	if err != nil {
		t.Fatal(err)
	}
	// 3 anchor seeds + 2 admitted attacks; cycle-2 near-misses are not admitted.
	if len(entries) != 5 {
		t.Fatalf("suite has %d files, want 5", len(entries))
	}

	// Cycle telemetry.
	cyclesRaw, err := os.ReadFile(filepath.Join(resultsDir, "cycles.jsonl"))
	if err != nil {
		t.Fatalf("cycles.jsonl: %v", err)
	}
	cycleLines := strings.Split(strings.TrimSpace(string(cyclesRaw)), "\n")
	if len(cycleLines) != 2 {
		t.Fatalf("cycle records = %d, want 2:\n%s", len(cycleLines), cyclesRaw)
	}
	var c1, c2 cycleRecord
	if err := json.Unmarshal([]byte(cycleLines[0]), &c1); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(cycleLines[1]), &c2); err != nil {
		t.Fatal(err)
	}
	if c1.Branch != "kintsugi/gen-001" || c1.Base != "main" || !c1.HealAccepted ||
		c1.AttackAdmitted != 2 || c1.PassedBefore != 0 || c1.Total != 5 || c1.PassedAfter != 5 || c1.Commit == "" {
		t.Fatalf("unexpected cycle 1 record: %+v", c1)
	}
	if c2.Branch != "kintsugi/gen-002" || c2.Base != "kintsugi/gen-001" || c2.HealAccepted ||
		c2.AttackAdmitted != 0 || c2.PassedBefore != 5 || c2.Total != 5 || c2.PassedAfter != 5 || c2.Failures != 0 {
		t.Fatalf("unexpected cycle 2 record: %+v", c2)
	}

	// Attempt telemetry: attack admissions, heal acceptance, and a tool call.
	attemptsRaw, err := os.ReadFile(filepath.Join(resultsDir, "attempts.jsonl"))
	if err != nil {
		t.Fatalf("attempts.jsonl: %v", err)
	}
	var attackAccepted, healAccepted, toolCalls int
	for _, line := range strings.Split(strings.TrimSpace(string(attemptsRaw)), "\n") {
		if line == "" {
			continue
		}
		var rec attemptRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("attempt line: %v", err)
		}
		switch rec.Kind {
		case "attack":
			if rec.Accepted && rec.Violation {
				attackAccepted++
			}
		case "heal":
			if rec.Accepted {
				healAccepted++
			}
		case "tool":
			toolCalls++
		}
	}
	if attackAccepted != 2 {
		t.Fatalf("accepted attack attempts = %d, want 2", attackAccepted)
	}
	if healAccepted < 1 {
		t.Fatalf("accepted heal attempts = %d, want >= 1", healAccepted)
	}
	if toolCalls < 1 {
		t.Fatalf("tool call records = %d, want >= 1", toolCalls)
	}

	// Novelty ledger and archive.
	if _, err := os.Stat(filepath.Join(resultsDir, "fingerprint.json")); err != nil {
		t.Fatalf("novelty ledger missing: %v", err)
	}
	archiveRaw, err := os.ReadFile(filepath.Join(root, "agents", "archive.json"))
	if err != nil {
		t.Fatalf("archive.json: %v", err)
	}
	var arch archiveFile
	if err := json.Unmarshal(archiveRaw, &arch); err != nil {
		t.Fatal(err)
	}
	if len(arch.Entries) != 2 || !arch.Entries[0].Accepted || arch.Entries[1].Accepted {
		t.Fatalf("unexpected archive entries: %+v", arch.Entries)
	}

	// Report generation over the telemetry written by the run.
	if err := runReport([]string{"-results", resultsDir}); err != nil {
		t.Fatalf("runReport: %v", err)
	}
	reportRaw, err := os.ReadFile(filepath.Join(resultsDir, "report.json"))
	if err != nil {
		t.Fatalf("report.json: %v", err)
	}
	var report reportData
	if err := json.Unmarshal(reportRaw, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Cycles) != 2 || report.TotalCalls == 0 {
		t.Fatalf("unexpected report data: cycles=%d calls=%d", len(report.Cycles), report.TotalCalls)
	}
	if _, err := os.Stat(filepath.Join(resultsDir, "report.html")); err != nil {
		t.Fatalf("report.html missing: %v", err)
	}
}
