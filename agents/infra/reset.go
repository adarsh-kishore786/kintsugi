package infra

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// runReset clears demo state so the harness starts from a clean stub
// floor: removes cycle worktrees, deletes kintsugi/gen-* branches,
// removes admitted attack-*.json schedules, near-misses and results.
// The main checkout and its store/ are never touched.
func runReset(args []string) error {
	fs := flag.NewFlagSet("reset", flag.ExitOnError)
	root := fs.String("root", ".", "repo root")
	suiteDir := fs.String("suite", "", "train suite dir (default <root>/suites/train)")
	resultsDir := fs.String("results", "", "results dir (default <root>/agents/results)")
	branchPrefix := fs.String("branch-prefix", "kintsugi/gen", "branch prefix of the evolution chain")
	_ = fs.Parse(args)

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if *suiteDir == "" {
		*suiteDir = filepath.Join(absRoot, "suites", "train")
	}
	if *resultsDir == "" {
		*resultsDir = filepath.Join(absRoot, "agents", "results")
	}
	return resetDemoState(absRoot, *suiteDir, *resultsDir, *branchPrefix)
}

func resetDemoState(root, suiteDir, resultsDir, prefix string) error {
	var removed []string

	// Remove cycle worktrees.
	wsDir := filepath.Join(root, "agents", "workspaces")
	if entries, err := os.ReadDir(wsDir); err == nil {
		for _, e := range entries {
			p := filepath.Join(wsDir, e.Name())
			if _, err := runGit(root, "worktree", "remove", "--force", p); err == nil {
				removed = append(removed, "worktree "+e.Name())
			}
		}
	}
	_ = os.RemoveAll(wsDir)
	_, _ = runGit(root, "worktree", "prune")

	// Delete evolution branches.
	if out, err := runGit(root, "for-each-ref", "--format=%(refname:short)", "refs/heads/"+prefix+"-*"); err == nil {
		for _, name := range strings.Fields(out) {
			if _, err := runGit(root, "branch", "-D", name); err == nil {
				removed = append(removed, "branch "+name)
			}
		}
	}

	// Remove admitted schedules from the train suite (keep seed-*.json).
	if entries, err := os.ReadDir(suiteDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || strings.HasPrefix(e.Name(), "seed-") {
				continue
			}
			if os.Remove(filepath.Join(suiteDir, e.Name())) == nil {
				removed = append(removed, "schedule "+e.Name())
			}
		}
	}
	// Remove the admission manifest.
	_ = os.Remove(filepath.Join(filepath.Dir(suiteDir), "manifest.jsonl"))

	// Runtime proposals directory.
	_ = os.RemoveAll(filepath.Join(root, "proposals"))

	// Near-miss pool, archive and results.
	_ = os.RemoveAll(filepath.Join(filepath.Dir(suiteDir), "nearmiss"))
	_ = os.Remove(filepath.Join(filepath.Dir(filepath.Dir(suiteDir)), "archive.json"))
	_ = os.RemoveAll(filepath.Join(filepath.Dir(filepath.Dir(suiteDir)), "archive"))
	if entries, err := os.ReadDir(resultsDir); err == nil {
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(resultsDir, e.Name()))
		}
	}
	if len(removed) > 0 {
		_ = os.Remove(filepath.Join(resultsDir, ".gitkeep"))
	}

	fmt.Printf("reset: clean demo state")
	if len(removed) > 0 {
		fmt.Printf(" (removed: %s)", strings.Join(removed, ", "))
	}
	fmt.Println()
	return nil
}
