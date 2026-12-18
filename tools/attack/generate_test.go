package attack

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestGenerateProducesValidSchedules(t *testing.T) {
	for _, profile := range []string{"crash-only", "partition-heavy", "delay-reorder", "mixed"} {
		t.Run(profile, func(t *testing.T) {
			dir := t.TempDir()
			res, err := Generate(GenerateOptions{
				Seed:    11,
				Count:   5,
				Profile: profile,
				Out:     filepath.Join(dir, "suites", "train"),
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Generated) != 5 {
				t.Fatalf("generated %d schedules, want 5", len(res.Generated))
			}
			for _, g := range res.Generated {
				s, err := loadScheduleFile(g.Path)
				if err != nil {
					t.Fatal(err)
				}
				if decision := Validate(s); !decision.Valid {
					t.Fatalf("generated schedule %s invalid: %+v", g.Hash, decision)
				}
				hash, err := ContentHash(s)
				if err != nil {
					t.Fatal(err)
				}
				if hash != g.Hash {
					t.Fatalf("file id %s does not match content hash %s", g.Hash, hash)
				}
			}
		})
	}
}

func TestGenerateDeterministic(t *testing.T) {
	run := func(t *testing.T) []string {
		t.Helper()
		dir := t.TempDir()
		res, err := Generate(GenerateOptions{Seed: 42, Count: 3, Profile: "mixed", Out: filepath.Join(dir, "suites", "train")})
		if err != nil {
			t.Fatal(err)
		}
		hashes := make([]string, 0, len(res.Generated))
		for _, g := range res.Generated {
			hashes = append(hashes, g.Hash)
		}
		return hashes
	}
	first := run(t)
	second := run(t)
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("run 1 and 2 differ at %d: %s vs %s", i, first[i], second[i])
		}
	}
}

func TestGenerateRefusesExistingSuiteWithoutFlag(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "suites", "train")
	if _, err := Generate(GenerateOptions{Seed: 1, Count: 1, Profile: "crash-only", Out: out}); err != nil {
		t.Fatal(err)
	}
	_, err := Generate(GenerateOptions{Seed: 2, Count: 1, Profile: "crash-only", Out: out})
	if err == nil {
		t.Fatal("generate seeded an existing suite without --seed-suite")
	}
	if _, err := Generate(GenerateOptions{Seed: 2, Count: 1, Profile: "crash-only", Out: out, SeedSuite: true}); err != nil {
		t.Fatalf("generate with --seed-suite: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("suite dir: %v", err)
	}
}

func loadScheduleFile(path string) (sim.Schedule, error) {
	return sim.LoadSchedule(path)
}
