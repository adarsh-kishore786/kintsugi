package orchestrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func TestRecordAndLoadRunRoundTrip(t *testing.T) {
	root := newRoot(t)
	s := validSchedule()
	run, err := verify.Run(s)
	if err != nil {
		t.Fatal(err)
	}
	wall := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	dir, err := RecordRun(root, s, run, wall, 42)
	if err != nil {
		t.Fatal(err)
	}
	scheduleHash, err := attack.ContentHash(s)
	if err != nil {
		t.Fatal(err)
	}
	storeHash, err := StoreHash(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "runs", scheduleHash, storeHash); dir != want {
		t.Fatalf("run dir = %s, want %s", dir, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "trace.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "verdict.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "meta.json")); err != nil {
		t.Fatal(err)
	}

	rec, ok, err := LoadRun(root, s)
	if err != nil || !ok {
		t.Fatalf("LoadRun ok=%v err=%v", ok, err)
	}
	if rec.ScheduleHash != scheduleHash || rec.StoreHash != storeHash {
		t.Fatalf("record keys = %s/%s, want %s/%s", rec.ScheduleHash, rec.StoreHash, scheduleHash, storeHash)
	}
	if rec.Verdict.Pass != run.Verdict.Pass || rec.Verdict.Invariant != run.Verdict.Invariant {
		t.Fatalf("stored verdict = %+v, want %+v", rec.Verdict, run.Verdict)
	}
	if len(rec.Trace) != len(run.Trace) {
		t.Fatalf("stored trace length = %d, want %d", len(rec.Trace), len(run.Trace))
	}
	if rec.WallTime != wall.Format(time.RFC3339) || rec.WallMs != 42 {
		t.Fatalf("stored telemetry = %s/%d", rec.WallTime, rec.WallMs)
	}

	// Re-recording the same run is idempotent, not an overwrite error.
	if _, err := RecordRun(root, s, run, wall.Add(time.Minute), 43); err != nil {
		t.Fatalf("idempotent RecordRun: %v", err)
	}
}

func TestRecordRunRefusesConflictingTrace(t *testing.T) {
	root := newRoot(t)
	s := validSchedule()
	run, err := verify.Run(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordRun(root, s, run, time.Now(), 1); err != nil {
		t.Fatal(err)
	}
	scheduleHash, err := attack.ContentHash(s)
	if err != nil {
		t.Fatal(err)
	}
	storeHash, err := StoreHash(root)
	if err != nil {
		t.Fatal(err)
	}
	tracePath := filepath.Join(root, "runs", scheduleHash, storeHash, "trace.jsonl")
	if err := os.WriteFile(tracePath, []byte(`{"at":0,"kind":"accept","node":0,"op":1}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = RecordRun(root, s, run, time.Now(), 1)
	if err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("RecordRun error = %v, want overwrite refusal", err)
	}
}

func TestFeedbackReportsCorruptRunArtifact(t *testing.T) {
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
	if _, err := RecordRun(root, s, run, time.Now(), 1); err != nil {
		t.Fatal(err)
	}
	scheduleHash, err := attack.ContentHash(s)
	if err != nil {
		t.Fatal(err)
	}
	storeHash, err := StoreHash(root)
	if err != nil {
		t.Fatal(err)
	}
	verdictPath := filepath.Join(RunDir(root, scheduleHash, storeHash), "verdict.json")
	if err := os.WriteFile(verdictPath, []byte(`{bad`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Feedback(FeedbackOptions{Root: root, Generation: 1}); err == nil {
		t.Fatal("feedback ignored a corrupt stored verdict")
	}
}

func TestStoreHashTracksStoreSources(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	writeStoreSource := func(root, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, "store"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "store", "api.go"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeStoreSource(rootA, "package store\n\nfunc A() bool { return false }\n")
	writeStoreSource(rootB, "package store\n\nfunc A() bool { return true }\n")

	hashA, err := StoreHash(rootA)
	if err != nil {
		t.Fatal(err)
	}
	hashB, err := StoreHash(rootB)
	if err != nil {
		t.Fatal(err)
	}
	if hashA == hashB {
		t.Fatal("store hash did not change with store source")
	}
	writeStoreSource(rootB, "package store\n\nfunc A() bool { return false }\n")
	hashB, err = StoreHash(rootB)
	if err != nil {
		t.Fatal(err)
	}
	if hashA != hashB {
		t.Fatalf("identical stores hashed differently: %s vs %s", hashA, hashB)
	}

	empty := t.TempDir()
	hashEmpty, err := StoreHash(empty)
	if err != nil {
		t.Fatal(err)
	}
	hashEmpty2, err := StoreHash(empty)
	if err != nil {
		t.Fatal(err)
	}
	if hashEmpty != hashEmpty2 {
		t.Fatal("missing store hash is not stable")
	}
}
