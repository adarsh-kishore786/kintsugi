package infra

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// branchInfo describes one cycle's evolution branch and its worktree.
type branchInfo struct {
	Root       string
	Base       string // main or the previous cycle's branch
	Branch     string // kintsugi/gen-NNN
	Worktree   string // agents/workspaces/gen-NNN
	Generation int
}

func (b branchInfo) storeDir() string { return filepath.Join(b.Worktree, "store") }

func runGit(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// latestGenBranch finds the highest-numbered branch matching
// <prefix>-NNN (e.g. kintsugi/gen-003). Returns ("", 0, nil) when none
// exists yet.
func latestGenBranch(root, prefix string) (string, int, error) {
	out, err := runGit(root, "for-each-ref", "--format=%(refname:short)", "refs/heads/"+prefix+"-*")
	if err != nil {
		return "", 0, err
	}
	var best string
	bestGen := 0
	for _, name := range strings.Fields(out) {
		suffix := strings.TrimPrefix(name, prefix+"-")
		n, perr := strconv.Atoi(suffix)
		if perr != nil {
			continue
		}
		if n > bestGen {
			bestGen = n
			best = name
		}
	}
	return best, bestGen, nil
}

// createCycleWorktree creates branch <prefix>-NNN from base and checks
// it out in a fresh worktree under agents/workspaces/gen-NNN. The user's
// checkout is never touched.
func worktreeDirName(branch string) string {
	r := strings.NewReplacer("/", "-", " ", "-")
	return r.Replace(branch)
}

func createCycleWorktree(root, prefix, base string, gen int) (branchInfo, error) {
	branch := fmt.Sprintf("%s-%03d", prefix, gen)
	wt := filepath.Join(root, "agents", "workspaces", worktreeDirName(branch))
	if _, err := os.Stat(wt); err == nil {
		return branchInfo{}, fmt.Errorf("worktree %s already exists (remove it or pick another generation)", wt)
	}
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		return branchInfo{}, err
	}
	if _, err := runGit(root, "worktree", "add", "-b", branch, wt, base); err != nil {
		return branchInfo{}, err
	}
	return branchInfo{Root: root, Base: base, Branch: branch, Worktree: wt, Generation: gen}, nil
}

// commitStore commits store/ changes in the cycle worktree on its branch.
func commitStore(b branchInfo, attemptID, invariants string, passed, total int) (string, error) {
	if _, err := runGit(b.Worktree, "add", "store"); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("store: accept %s (%s) — suite %d/%d\n\nAccepted by the Kintsugi harness. Attempt log: agents/results/attempts.jsonl", attemptID, invariants, passed, total)
	if _, err := runGit(b.Worktree, "commit", "-m", msg); err != nil {
		return "", err
	}
	sha, err := runGit(b.Worktree, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "committed", nil
	}
	return sha, nil
}

// cleanupFailedCycle removes a cycle's worktree and its (empty) branch.
func cleanupFailedCycle(b branchInfo) error {
	if _, err := runGit(b.Root, "worktree", "remove", "--force", b.Worktree); err != nil {
		return err
	}
	_, err := runGit(b.Root, "branch", "-D", b.Branch)
	return err
}
