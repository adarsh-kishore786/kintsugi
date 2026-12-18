package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
)

func TestGenerateAdmitFeedbackCLI(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	code, stdout, stderr := runCLI(t, "attack", "generate", "--seed", "5", "--count", "1", "--profile", "mixed", "--out", "suites/train", "--json")
	if code != 0 {
		t.Fatalf("generate exit = %d, stderr = %s", code, stderr)
	}
	var gen attack.GenerateResult
	if err := json.Unmarshal([]byte(stdout), &gen); err != nil || len(gen.Generated) != 1 {
		t.Fatalf("generate output = %s, err = %v", stdout, err)
	}
	raw, err := os.ReadFile(gen.Generated[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(gen.Generated[0].Path); err != nil {
		t.Fatal(err)
	}
	propDir := filepath.Join(dir, "proposals")
	if err := os.MkdirAll(propDir, 0o755); err != nil {
		t.Fatal(err)
	}
	proposal := `{"attempt_id":"a1","mode":"hypothesis","schedule":` + string(raw) + `}`
	if err := os.WriteFile(filepath.Join(propDir, "p.json"), []byte(proposal), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr = runCLI(t, "orchestrate", "admit", "--proposals", propDir, "--generation", "1", "--json")
	if code != 0 {
		t.Fatalf("admit exit = %d, stderr = %s", code, stderr)
	}
	var admit orchestrate.AdmitResult
	if err := json.Unmarshal([]byte(stdout), &admit); err != nil || len(admit.Admitted) != 1 {
		t.Fatalf("admit output = %s, err = %v", stdout, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "suites", "train", admit.Admitted[0]+".json")); err != nil {
		t.Fatalf("admitted schedule missing: %v", err)
	}

	// Re-running the same proposals is idempotent and exits 0.
	code, stdout, stderr = runCLI(t, "orchestrate", "admit", "--proposals", propDir, "--generation", "1", "--json")
	if code != 0 {
		t.Fatalf("idempotent admit exit = %d, stderr = %s", code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &admit); err != nil || len(admit.Duplicates) != 1 {
		t.Fatalf("idempotent admit output = %s, err = %v", stdout, err)
	}

	code, stdout, stderr = runCLI(t, "orchestrate", "feedback", "--generation", "1", "--json")
	if code != 0 {
		t.Fatalf("feedback exit = %d, stderr = %s", code, stderr)
	}
	var records []orchestrate.FeedbackRecord
	if err := json.Unmarshal([]byte(stdout), &records); err != nil || len(records) != 1 {
		t.Fatalf("feedback output = %s, err = %v", stdout, err)
	}
	if records[0].AtomCount == 0 || len(records[0].Atoms) != records[0].AtomCount {
		t.Fatalf("feedback atoms = %+v", records[0])
	}
}

func TestAdmitInvalidProposalExitsOne(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("proposals", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("proposals", "bad.json"), []byte(`{"seed":1,"nodes":3,"events":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, _ := runCLI(t, "orchestrate", "admit", "--proposals", "proposals", "--generation", "1", "--json")
	if code != 1 {
		t.Fatalf("admit invalid exit = %d, want 1", code)
	}
}

func TestPatchRejectsOutsideStoreExitOne(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	diff := filepath.Join(dir, "bad.diff")
	if err := os.WriteFile(diff, []byte("--- a/sim/sim.go\n+++ b/sim/sim.go\n@@ -1 +1 @@\n-package sim\n+package sim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runCLI(t, "orchestrate", "patch", "--diff", diff, "--json")
	if code != 1 {
		t.Fatalf("patch outside store exit = %d, want 1 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout, `"rejection_reason": "patch_parse"`) {
		t.Fatalf("patch output = %s", stdout)
	}
}

func TestLoopAndServeFlagValidation(t *testing.T) {
	code, _, _ := runCLI(t, "orchestrate", "loop", "--admission", "bogus")
	if code != 2 {
		t.Fatalf("loop bad admission exit = %d, want 2", code)
	}
	code, _, _ = runCLI(t, "orchestrate", "loop", "--budget", "zero")
	if code != 2 {
		t.Fatalf("loop bad budget exit = %d, want 2", code)
	}
	code, _, _ = runCLI(t, "orchestrate", "serve", "--port", "0")
	if code != 2 {
		t.Fatalf("serve bad port exit = %d, want 2", code)
	}
}
