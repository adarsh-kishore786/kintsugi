package orchestrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func scheduleWithSeed(seed int64) sim.Schedule {
	s := validSchedule()
	s.Seed = seed
	return s
}

func TestAdmitAppliesPerGenerationQuota(t *testing.T) {
	root := newRoot(t)
	proposals := filepath.Join(root, "proposals")
	for i := 0; i < 10; i++ {
		writeProposal(t, proposals, "p"+string(rune('a'+i))+".json", scheduleWithSeed(100+int64(i)), nil)
	}
	res, err := Admit(AdmitOptions{Root: root, Proposals: proposals, Generation: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Admitted) != 8 {
		t.Fatalf("admitted = %d, want 8", len(res.Admitted))
	}
	rejected := 0
	for _, rec := range res.Records {
		if rec.Status == "rejected" {
			rejected++
			if len(rec.Codes) != 1 || rec.Codes[0] != "quota_generation_exhausted" {
				t.Fatalf("quota rejection codes = %v", rec.Codes)
			}
		}
	}
	if rejected != 2 {
		t.Fatalf("quota rejected = %d, want 2", rejected)
	}
	manifest, err := LoadManifest(ManifestPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest) != 8 {
		t.Fatalf("manifest entries = %d, want 8", len(manifest))
	}

	// A new generation gets a fresh quota.
	more := filepath.Join(root, "more")
	writeProposal(t, more, "new.json", scheduleWithSeed(200), nil)
	res, err = Admit(AdmitOptions{Root: root, Proposals: more, Generation: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Admitted) != 1 {
		t.Fatalf("generation 2 admitted = %d, want 1", len(res.Admitted))
	}
}

func TestAdmitExplicitFilesSubset(t *testing.T) {
	root := newRoot(t)
	proposals := filepath.Join(root, "proposals")
	for i := 0; i < 3; i++ {
		writeProposal(t, proposals, "p"+string(rune('a'+i))+".json", scheduleWithSeed(300+int64(i)), nil)
	}
	paths, err := scheduleFiles(proposals)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Admit(AdmitOptions{Root: root, Proposals: proposals, Generation: 1, Files: paths[:2]})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Admitted) != 2 || len(res.Records) != 2 {
		t.Fatalf("subset admit = %+v", res)
	}
}

func TestAdmitDedupsAgainstHeldoutAndBatch(t *testing.T) {
	root := newRoot(t)
	heldout := scheduleWithSeed(400)
	raw, err := json.MarshalIndent(heldout, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "suites", "heldout", "held.json"), append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	proposals := filepath.Join(root, "proposals")
	writeProposal(t, proposals, "a.json", heldout, nil)
	writeProposal(t, proposals, "b.json", heldout, nil)
	writeProposal(t, proposals, "c.json", scheduleWithSeed(401), nil)

	res, err := Admit(AdmitOptions{Root: root, Proposals: proposals, Generation: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Admitted) != 1 || len(res.Duplicates) != 2 {
		t.Fatalf("admit = %+v", res)
	}
	// heldout remains untouched.
	after, err := os.ReadFile(filepath.Join(root, "suites", "heldout", "held.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(append(raw, '\n')) {
		t.Fatal("heldout schedule was modified")
	}
}

func TestConsumeProposalsHonorsAdmissionModesAndRate(t *testing.T) {
	root := newRoot(t)
	proposals := filepath.Join(root, "proposals")
	for i := 0; i < 3; i++ {
		writeProposal(t, proposals, "p"+string(rune('a'+i))+".json", scheduleWithSeed(500+int64(i)), nil)
	}

	admitted, err := consumeProposals(root, "frozen", 1, 0)
	if err != nil || len(admitted) != 0 {
		t.Fatalf("frozen admitted=%v err=%v", admitted, err)
	}
	admitted, err = consumeProposals(root, "live", 1, 0.5)
	if err != nil || len(admitted) != 2 {
		t.Fatalf("live rate 0.5 admitted=%v err=%v", admitted, err)
	}
	admitted, err = consumeProposals(root, "live", 1, 0)
	if err != nil || len(admitted) != 1 {
		t.Fatalf("live remaining admitted=%v err=%v", admitted, err)
	}

	bankRoot := newRoot(t)
	writeProposal(t, filepath.Join(bankRoot, "proposals", "bank"), "b.json", scheduleWithSeed(600), nil)
	admitted, err = consumeProposals(bankRoot, "bank", 1, 0)
	if err != nil || len(admitted) != 1 {
		t.Fatalf("bank admitted=%v err=%v", admitted, err)
	}
}

func TestFeedbackUsesStoredRunArtifact(t *testing.T) {
	root := newRoot(t)
	s := validSchedule()
	writeProposal(t, filepath.Join(root, "proposals"), "p.json", s, nil)
	if _, err := Admit(AdmitOptions{Root: root, Proposals: filepath.Join(root, "proposals"), Generation: 1}); err != nil {
		t.Fatal(err)
	}
	run, err := verify.Run(s)
	if err != nil {
		t.Fatal(err)
	}
	wall := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
	if _, err := RecordRun(root, s, run, wall, 77); err != nil {
		t.Fatal(err)
	}

	// Rewrite the stored verdict to prove feedback reads the artifact
	// instead of re-running the compiled-in store.
	scheduleHash, err := attack.ContentHash(s)
	if err != nil {
		t.Fatal(err)
	}
	storeHash, err := StoreHash(root)
	if err != nil {
		t.Fatal(err)
	}
	verdictPath := filepath.Join(RunDir(root, scheduleHash, storeHash), "verdict.json")
	if err := os.WriteFile(verdictPath, []byte(`{"pass":true}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	records, err := Feedback(FeedbackOptions{Root: root, Generation: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("feedback records = %d", len(records))
	}
	rec := records[0]
	if !rec.Pass {
		t.Fatalf("feedback did not use stored verdict: %+v", rec)
	}
	if rec.WallTime != wall.Format(time.RFC3339) || rec.WallMs != 77 {
		t.Fatalf("feedback telemetry = %s/%d", rec.WallTime, rec.WallMs)
	}
}

func TestParseBudget(t *testing.T) {
	cases := []struct {
		in   string
		want int
		bad  bool
	}{
		{"", 1, false},
		{"3", 3, false},
		{"generations=4", 4, false},
		{"0", 0, true},
		{"-1", 0, true},
		{"zero", 0, true},
	}
	for _, tc := range cases {
		got, err := parseBudget(tc.in)
		if tc.bad {
			if err == nil {
				t.Fatalf("parseBudget(%q) = %d, want error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("parseBudget(%q) = %d, %v, want %d", tc.in, got, err, tc.want)
		}
	}
}

func TestClusterFailuresDeterministic(t *testing.T) {
	failures := []ScheduleOutcome{
		{Schedule: "b.json", Invariant: "liveness-floor", PrefixShape: "x,y"},
		{Schedule: "a.json", Invariant: "liveness-floor", PrefixShape: "x,y"},
		{Schedule: "c.json", Invariant: "monotonic-reads", PrefixShape: "z"},
	}
	clusters := clusterFailures(failures)
	if len(clusters) != 2 {
		t.Fatalf("clusters = %+v", clusters)
	}
	if clusters[0].Invariant != "liveness-floor" || !reflect.DeepEqual(clusters[0].Schedules, []string{"a.json", "b.json"}) {
		t.Fatalf("first cluster = %+v", clusters[0])
	}
	if clusters[1].Invariant != "monotonic-reads" || !reflect.DeepEqual(clusters[1].Schedules, []string{"c.json"}) {
		t.Fatalf("second cluster = %+v", clusters[1])
	}
}

func TestUnifiedPatchAppliesToStore(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "store"), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := "package store\nfunc A() bool { return false }\nfunc B() bool { return false }\n"
	if err := os.WriteFile(filepath.Join(root, "store", "api.go"), []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	diff := "diff --git a/store/api.go b/store/api.go\n" +
		"--- a/store/api.go\n+++ b/store/api.go\n" +
		"@@ -1,3 +1,3 @@\n" +
		" package store\n" +
		"-func A() bool { return false }\n" +
		"+func A() bool { return true }\n" +
		" func B() bool { return false }\n"
	p, err := parsePatch(diff)
	if err != nil {
		t.Fatal(err)
	}
	if p.format != "unified" {
		t.Fatalf("format = %q", p.format)
	}
	files, err := p.applyTo(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != "store/api.go" {
		t.Fatalf("files = %v", files)
	}
	got, err := os.ReadFile(filepath.Join(root, "store", "api.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "func A() bool { return true }") {
		t.Fatalf("patched file = %q", got)
	}
}

func TestParsePatchMalformed(t *testing.T) {
	if _, err := parsePatch("FILE: store/api.go\n<<<<<<< SEARCH\nx\n=======\ny\n"); err == nil {
		t.Fatal("unterminated SEARCH block accepted")
	}
	if _, err := parsePatch("not a patch at all\n"); err == nil {
		t.Fatal("non-patch text accepted")
	}
}
