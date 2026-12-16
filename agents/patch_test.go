package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAndApplySearchReplace(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "store"), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := "package store\n\nfunc (c *Cluster) Put(k, v string) bool { return false }\n"
	if err := os.WriteFile(filepath.Join(dir, "store", "api.go"), []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	raw := "Here is the fix:\n```\nFILE: store/api.go\n<<<<<<< SEARCH\nfunc (c *Cluster) Put(k, v string) bool { return false }\n=======\nfunc (c *Cluster) Put(k, v string) bool { c.Store(k, v); return true }\n>>>>>>> REPLACE\n```\n"
	p, err := parsePatch(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	changed, err := p.applyToDir(dir)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(changed) != 1 || changed[0] != "store/api.go" {
		t.Fatalf("changed = %v", changed)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "store", "api.go"))
	if !strings.Contains(string(got), "c.Store(k, v)") {
		t.Fatalf("patch not applied: %s", got)
	}
}

func TestParseFullBlock(t *testing.T) {
	dir := t.TempDir()
	raw := "FILE: store/new.go\n<<<<<<< FULL\npackage store\n\nconst X = 1\n>>>>>>> END\n"
	p, err := parsePatch(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := p.applyToDir(dir); err != nil {
		t.Fatalf("apply: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "store", "new.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "package store\n\nconst X = 1" {
		t.Fatalf("got %q", got)
	}
}

func TestPatchRejectsOutsideStore(t *testing.T) {
	raw := "FILE: sim/sim.go\n<<<<<<< SEARCH\nx\n=======\ny\n>>>>>>> REPLACE\n"
	if _, err := parsePatch(raw); err == nil {
		t.Fatal("expected path outside store/ to be rejected")
	}
}

func TestEvaluateCurrentStubFailsLiveness(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	suite := filepath.Join(root, "agents", "suite", "train")
	paths, err := suiteFiles(suite)
	if err != nil {
		t.Fatal(err)
	}
	results, _, err := evaluateCurrent(root, paths)
	if err != nil {
		t.Fatalf("evaluateCurrent: %v", err)
	}
	if len(results) != len(paths) {
		t.Fatalf("got %d results for %d schedules", len(results), len(paths))
	}
	for _, r := range results {
		if r.Pass {
			t.Errorf("%s passed on the stub store", r.Schedule)
		}
		if r.Invariant != "liveness-floor" {
			t.Errorf("%s: invariant = %q, want liveness-floor", r.Schedule, r.Invariant)
		}
	}
}
