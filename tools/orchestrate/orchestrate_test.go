package orchestrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func validSchedule() sim.Schedule {
	return sim.Schedule{
		Seed:  9,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 12, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}
}

func writeProposal(t *testing.T, dir, name string, s sim.Schedule, provenance map[string]any) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	envelope := map[string]any{"schedule": s}
	for k, v := range provenance {
		envelope[k] = v
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "suites", "train"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "suites", "heldout"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAdmitWritesSuiteAndManifestIdempotently(t *testing.T) {
	root := newRoot(t)
	proposals := filepath.Join(root, "proposals")
	writeProposal(t, proposals, "a.json", validSchedule(), map[string]any{
		"attempt_id":         "a1",
		"mode":               "hypothesis",
		"targeted_invariant": "liveness-floor",
	})

	res, err := Admit(AdmitOptions{Root: root, Proposals: proposals, Generation: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Admitted) != 1 || len(res.Records) != 1 || res.Records[0].Status != "admitted" {
		t.Fatalf("admit result = %+v", res)
	}
	hash := res.Admitted[0]
	if _, err := os.Stat(filepath.Join(root, "suites", "train", hash+".json")); err != nil {
		t.Fatalf("schedule file: %v", err)
	}
	manifest, err := LoadManifest(ManifestPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest) != 1 || manifest[0].Hash != hash || manifest[0].Generation != 1 {
		t.Fatalf("manifest = %+v", manifest)
	}
	if manifest[0].Provenance == nil {
		t.Fatal("provenance missing from manifest")
	}

	again, err := Admit(AdmitOptions{Root: root, Proposals: proposals, Generation: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Admitted) != 0 || len(again.Duplicates) != 1 {
		t.Fatalf("second admit = %+v", again)
	}
	if again.RejectedOutright() {
		t.Fatal("duplicate-only rerun counted as rejected outright")
	}
	manifest, err = LoadManifest(ManifestPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest) != 1 {
		t.Fatalf("manifest grew on idempotent rerun: %+v", manifest)
	}
}

func TestAdmitRejectsInvalidProposal(t *testing.T) {
	root := newRoot(t)
	proposals := filepath.Join(root, "proposals")
	writeProposal(t, proposals, "bad.json", sim.Schedule{Seed: 1, Nodes: 3, Events: []sim.Event{}}, nil)

	res, err := Admit(AdmitOptions{Root: root, Proposals: proposals, Generation: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Admitted) != 0 || !res.RejectedOutright() {
		t.Fatalf("admit result = %+v", res)
	}
}

func TestFeedbackReportsVerdictAtomsAndNewAtoms(t *testing.T) {
	root := newRoot(t)
	proposals := filepath.Join(root, "proposals")
	writeProposal(t, proposals, "a.json", validSchedule(), map[string]any{"attempt_id": "a1"})
	admit, err := Admit(AdmitOptions{Root: root, Proposals: proposals, Generation: 1})
	if err != nil {
		t.Fatal(err)
	}

	records, err := Feedback(FeedbackOptions{Root: root, Generation: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("feedback records = %d, want 1", len(records))
	}
	rec := records[0]
	if rec.Hash != admit.Admitted[0] {
		t.Fatalf("record hash = %s, want %s", rec.Hash, admit.Admitted[0])
	}
	if rec.Pass {
		t.Fatal("stub store passed the liveness floor; feedback should report the failure")
	}
	if rec.Invariant == "" || rec.TraceLine == 0 {
		t.Fatalf("failure fields missing: %+v", rec)
	}
	if rec.AtomCount != len(rec.Atoms) {
		t.Fatalf("atom count %d, want %d", rec.AtomCount, len(rec.Atoms))
	}
	if len(rec.NewAtoms) == 0 || len(rec.NewAtoms) > 32 {
		t.Fatalf("new atoms = %v", rec.NewAtoms)
	}

	filtered, err := Feedback(FeedbackOptions{Root: root, Generation: 1, Schedule: rec.Hash})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 {
		t.Fatalf("filtered feedback records = %d, want 1", len(filtered))
	}
}

func TestParsePatchRejectsPathsOutsideStore(t *testing.T) {
	_, err := parsePatch("diff --git a/sim/sim.go b/sim/sim.go\n--- a/sim/sim.go\n+++ b/sim/sim.go\n")
	if err == nil {
		t.Fatal("patch outside store/ accepted")
	}
	_, err = parsePatch("FILE: agents/agents.go\n<<<<<<< FULL\npackage agents\n>>>>>>> END\n")
	if err == nil {
		t.Fatal("block patch outside store/ accepted")
	}
}

func TestBlockPatchAppliesToStoreOnly(t *testing.T) {
	root := t.TempDir()
	storeDir := filepath.Join(root, "store")
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "api.go"), []byte("package store\n\nfunc A() bool { return false }\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	p, err := parsePatch("FILE: store/api.go\n<<<<<<< SEARCH\nfunc A() bool { return false }\n=======\nfunc A() bool { return true }\n>>>>>>> REPLACE\n")
	if err != nil {
		t.Fatal(err)
	}
	files, err := p.applyTo(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != "store/api.go" {
		t.Fatalf("changed files = %v", files)
	}
	raw, err := os.ReadFile(filepath.Join(storeDir, "api.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "package store\n\nfunc A() bool { return true }\n" {
		t.Fatalf("api.go = %q", raw)
	}
}

func TestComputeStatsCountsSuiteVerdicts(t *testing.T) {
	root := newRoot(t)
	raw, err := json.Marshal(validSchedule())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "suites", "train", "schedule.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := ComputeStats(root)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Total != 1 || res.Stats.Passed != 0 || res.Stats.Failed != 1 {
		t.Fatalf("stats = %+v", res.Stats)
	}
	if len(res.Results) != 1 || res.Results[0].Pass {
		t.Fatalf("results = %+v", res.Results)
	}
	if res.Stats.Updated == "" {
		t.Fatal("updated telemetry missing")
	}
}
