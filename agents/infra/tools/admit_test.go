package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
)

func admissionSchedule(seed int64, key string) sim.Schedule {
	return sim.Schedule{
		Seed:  seed,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: key, Value: "1", To: 0}},
			{At: 12, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: key, To: 0}},
		},
	}
}

func writeAdmissionProposal(t *testing.T, dir string, s sim.Schedule, attemptID, mode string) string {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	envelope := fmt.Sprintf(
		`{"hypothesis":"stale read after ack","targeted_invariant":"no-lost-acknowledged-write","attempt_id":%q,"mode":%q,"schedule":%s}`,
		attemptID, mode, raw,
	)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, attemptID+".json")
	if err := os.WriteFile(path, []byte(envelope), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAdmitEnvelopeWritesScheduleAndManifestWithProvenance(t *testing.T) {
	root := t.TempDir()
	tr := &InfraTools{Root: root}
	s := admissionSchedule(901, "admit-alpha")
	proposal := writeAdmissionProposal(t, filepath.Join(root, "proposals"), s, "attack-g1-1-r0", "hypothesis")

	res, err := tr.Admit(proposal, 1)
	if err != nil {
		t.Fatalf("Admit: %v", err)
	}
	wantHash, err := attack.ContentHash(s)
	if err != nil {
		t.Fatal(err)
	}
	if res.Hash != wantHash || res.File != wantHash+".json" {
		t.Fatalf("admit result = %+v, want hash %s", res, wantHash)
	}
	admittedPath := filepath.Join(root, "suites", "train", wantHash+".json")
	raw, err := os.ReadFile(admittedPath)
	if err != nil {
		t.Fatalf("admitted schedule: %v", err)
	}
	got, err := sim.ParseSchedule(raw)
	if err != nil || got.Seed != s.Seed || len(got.Events) != len(s.Events) {
		t.Fatalf("admitted schedule mismatch: %+v (err %v)", got, err)
	}

	manifestRaw, err := os.ReadFile(filepath.Join(root, "suites", "manifest.jsonl"))
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(manifestRaw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("manifest lines = %d, want 1", len(lines))
	}
	var entry struct {
		Hash       string         `json:"hash"`
		Generation int            `json:"generation"`
		Provenance map[string]any `json:"provenance"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Hash != wantHash || entry.Generation != 1 {
		t.Fatalf("manifest entry = %+v", entry)
	}
	if entry.Provenance["attempt_id"] != "attack-g1-1-r0" || entry.Provenance["mode"] != "hypothesis" {
		t.Fatalf("manifest provenance = %+v", entry.Provenance)
	}

	// Re-admitting the same proposal is rejected as a duplicate.
	if _, err := tr.Admit(proposal, 1); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate admit err = %v, want duplicate error", err)
	}
}

func TestAdmitRejectsLivenessFloorTarget(t *testing.T) {
	root := t.TempDir()
	tr := &InfraTools{Root: root}
	s := admissionSchedule(903, "admit-liveness")
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "proposals")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "attack-liveness.json")
	envelope := fmt.Sprintf(`{"hypothesis":"stub refuses writes","targeted_invariant":"liveness-floor","attempt_id":"attack-liveness","mode":"swarm","schedule":%s}`, raw)
	if err := os.WriteFile(path, []byte(envelope), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Admit(path, 1); err == nil || !strings.Contains(err.Error(), "liveness-floor") {
		t.Fatalf("liveness-floor admit err = %v, want rejection", err)
	}
}

func TestAdmitRejectsInvalidProposal(t *testing.T) {
	root := t.TempDir()
	tr := &InfraTools{Root: root}
	bad := sim.Schedule{
		Seed:  902,
		Nodes: 5,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
			{At: 12, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k", To: 0}},
		},
	}
	proposal := writeAdmissionProposal(t, filepath.Join(root, "proposals"), bad, "attack-g1-bad", "mutation")
	if _, err := tr.Admit(proposal, 1); err == nil {
		t.Fatal("invalid proposal was admitted")
	}
	if entries, err := os.ReadDir(filepath.Join(root, "suites", "train")); err == nil && len(entries) != 0 {
		t.Fatalf("invalid proposal wrote suite files: %v", entries)
	}
}

func TestAdmitDedupsAgainstManifest(t *testing.T) {
	root := t.TempDir()
	tr := &InfraTools{Root: root}
	s := admissionSchedule(903, "admit-manifest-dup")
	hash, err := attack.ContentHash(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "suites"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifestLine := fmt.Sprintf(`{"hash":%q,"generation":1}`, hash) + "\n"
	if err := os.WriteFile(filepath.Join(root, "suites", "manifest.jsonl"), []byte(manifestLine), 0o644); err != nil {
		t.Fatal(err)
	}
	proposal := writeAdmissionProposal(t, filepath.Join(root, "proposals"), s, "attack-g1-manifest-dup", "swarm")
	if _, err := tr.Admit(proposal, 1); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("manifest duplicate admit err = %v, want duplicate error", err)
	}
}

func TestAdmitEnforcesPerGenerationQuota(t *testing.T) {
	root := t.TempDir()
	tr := &InfraTools{Root: root}
	propDir := filepath.Join(root, "proposals")
	// Built-in admission quota is 8 per generation.
	for i := 0; i < 8; i++ {
		s := admissionSchedule(int64(910+i), fmt.Sprintf("quota-key-%d", i))
		proposal := writeAdmissionProposal(t, propDir, s, fmt.Sprintf("attack-g1-%d", i), "hypothesis")
		if _, err := tr.Admit(proposal, 1); err != nil {
			t.Fatalf("admit %d: %v", i, err)
		}
	}
	s := admissionSchedule(999, "quota-key-overflow")
	proposal := writeAdmissionProposal(t, propDir, s, "attack-g1-overflow", "hypothesis")
	if _, err := tr.Admit(proposal, 1); err == nil {
		t.Fatal("9th admission in generation 1 succeeded despite quota")
	}
	// The next generation gets a fresh quota.
	if _, err := tr.Admit(proposal, 2); err != nil {
		t.Fatalf("generation 2 admission rejected: %v", err)
	}
}
