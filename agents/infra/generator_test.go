package infra

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/tools/attack"
)

func TestGeneratedSchedulesPassRealValidator(t *testing.T) {
	profiles := []string{"crash", "partition", "delay-reorder", "mixed"}
	checked := 0
	for i := 0; i < 40; i++ {
		profile := profiles[i%len(profiles)]
		s, err := generateSchedule(int64(1000+i), profile)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		d := attack.Validate(s)
		if !d.Valid {
			t.Fatalf("seed %d profile %s rejected: %+v", 1000+i, profile, d.Issues)
		}
		checked++
	}
	if checked != 40 {
		t.Fatalf("checked = %d", checked)
	}
}

func TestGeneratorDeterministic(t *testing.T) {
	a, _ := generateSchedule(4242, "mixed")
	b, _ := generateSchedule(4242, "mixed")
	ra, _ := json.Marshal(a)
	rb, _ := json.Marshal(b)
	if string(ra) != string(rb) {
		t.Fatal("generator not deterministic for same seed")
	}
}

func TestGenerateSuiteWritesFiles(t *testing.T) {
	dir := t.TempDir()
	if err := generateSuite(dir, 5, 7000, false); err != nil {
		t.Fatal(err)
	}
	if err := generateSuite(filepath.Join(dir, "heldout"), 3, 7000, true); err != nil {
		t.Fatal(err)
	}
	entries, _ := filepath.Glob(filepath.Join(dir, "seed-*.json"))
	if len(entries) != 5 {
		t.Fatalf("train entries = %d", len(entries))
	}
	held, _ := filepath.Glob(filepath.Join(dir, "heldout", "heldout-*.json"))
	if len(held) != 3 {
		t.Fatalf("heldout entries = %d", len(held))
	}
}
