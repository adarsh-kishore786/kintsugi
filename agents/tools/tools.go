package tools

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
)

// ScheduleResult is one verdict from the evaluator (agents/eval).
type ScheduleResult struct {
	Schedule  string   `json:"schedule"`
	Seed      int64    `json:"seed"`
	Pass      bool     `json:"pass"`
	Invariant string   `json:"invariant,omitempty"`
	Op        int      `json:"op,omitempty"`
	TraceLine int      `json:"traceLine,omitempty"`
	Detail    string   `json:"detail,omitempty"`
	Prefix    []string `json:"prefix,omitempty"`
}

// Outcome is the result of the evaluation cascade for one candidate patch.
type Outcome struct {
	ApplyOK         bool
	CompileOK       bool
	Results         []ScheduleResult
	SuitePassed     int
	SuiteTotal      int
	RejectionReason string
	Detail          string
	ApplyMs         int64
	BuildMs         int64
	VerifyMs        int64
	ChangedFiles    []string
}

// Tools is the seam between the agent loops and the deterministic
// testbed. Placeholder implements it today; when infra wires the
// `kintsugi` command backends, a new implementation replaces it behind
// this interface (manual swap, no auto-detection).
type Tools interface {
	// RunSuite evaluates the store at storeDir against the given
	// schedule files.
	RunSuite(storeDir string, schedulePaths []string) ([]ScheduleResult, error)

	// Cascade evaluates a candidate patch against a base store directory:
	// apply+build -> failing schedules (stage 2) -> full suite (stage 3).
	Cascade(storeDir string, suitePaths []string, failingPaths []string, patch *Patch) (Outcome, error)

	// Validate checks a proposed schedule against the contract + bounds.
	Validate(s sim.Schedule) error

	// Admit appends a schedule to the train suite directory.
	Admit(suiteDir string, s sim.Schedule, name string) (string, error)
}

// Placeholder is the Tools implementation: real infra validator and
// verifier, with temp-copy evaluation using agents/eval.
type Placeholder struct {
	// Root is the harness repo root (source of go.mod, sim/,
	// tools/verify, tools/attack, agents/eval). The store under test is
	// copied from the caller-supplied storeDir (a cycle worktree's store/).
	Root string
}

// RunSuite evaluates the store at storeDir against schedulePaths.
func (p *Placeholder) RunSuite(storeDir string, schedulePaths []string) ([]ScheduleResult, error) {
	tmp, err := p.prepareTempCopy(storeDir, nil)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	return evalIn(tmp, schedulePaths)
}

// Cascade runs the cheap-to-expensive evaluation cascade for one patch.
func (p *Placeholder) Cascade(storeDir string, suitePaths []string, failingPaths []string, patch *Patch) (Outcome, error) {
	var out Outcome
	out.SuiteTotal = len(suitePaths)

	applyStart := time.Now()
	tmp, err := p.prepareTempCopy(storeDir, patch)
	if err != nil {
		out.ApplyOK = false
		out.RejectionReason = "patch_apply"
		out.Detail = err.Error()
		out.ApplyMs = time.Since(applyStart).Milliseconds()
		return out, nil
	}
	defer os.RemoveAll(tmp)
	out.ApplyOK = true
	out.ApplyMs = time.Since(applyStart).Milliseconds()
	if patch != nil {
		out.ChangedFiles = patch.ChangedFiles()
	}

	// Stage 1: compile.
	buildStart := time.Now()
	stderr, err := buildIn(tmp)
	out.BuildMs = time.Since(buildStart).Milliseconds()
	if err != nil {
		out.CompileOK = false
		out.RejectionReason = "compile_error"
		out.Detail = truncate(strings.TrimSpace(stderr), 800)
		return out, nil
	}
	out.CompileOK = true

	// Stage 2: at least one failing schedule must now pass (strict
	// improvement pre-check). Partial fixes are allowed.
	verifyStart := time.Now()
	if len(failingPaths) > 0 {
		failingResults, err := evalIn(tmp, failingPaths)
		if err != nil {
			return out, err
		}
		improved := 0
		for _, r := range failingResults {
			if r.Pass {
				improved++
			}
		}
		if improved == 0 {
			out.VerifyMs = time.Since(verifyStart).Milliseconds()
			out.RejectionReason = "no_improvement"
			out.Detail = fmt.Sprintf("none of the %d failing schedules now pass", len(failingPaths))
			return out, nil
		}
	}

	// Stage 3: full suite.
	results, err := evalIn(tmp, suitePaths)
	if err != nil {
		return out, err
	}
	out.VerifyMs = time.Since(verifyStart).Milliseconds()
	out.Results = results
	for _, r := range results {
		if r.Pass {
			out.SuitePassed++
		}
	}
	return out, nil
}

// Validate checks a proposed schedule with infra's real validator
// (tools/attack, bounds-driven).
func (p *Placeholder) Validate(s sim.Schedule) error {
	d := attack.Validate(s)
	if d.Valid {
		return nil
	}
	var parts []string
	for _, issue := range d.Issues {
		if issue.Event != nil {
			parts = append(parts, fmt.Sprintf("event %d: %s: %s", *issue.Event, issue.Code, issue.Detail))
		} else {
			parts = append(parts, fmt.Sprintf("%s: %s", issue.Code, issue.Detail))
		}
	}
	if len(parts) == 0 {
		return fmt.Errorf("invalid schedule: %v", d.Codes)
	}
	return fmt.Errorf("invalid schedule: %s", strings.Join(parts, "; "))
}

// Admit writes a validated schedule into the train suite directory.
func (p *Placeholder) Admit(suiteDir string, s sim.Schedule, name string) (string, error) {
	if err := p.Validate(s); err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	path := filepath.Join(suiteDir, name)
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("admit: %s already exists", path)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// prepareTempCopy copies the harness's sim/tools/verify/tools/attack/
// agents/eval/go.mod plus the given store directory into a temp module
// and optionally applies a patch to store/.
func (p *Placeholder) prepareTempCopy(storeDir string, patch *Patch) (string, error) {
	tmp, err := os.MkdirTemp("", "kintsugi-eval-")
	if err != nil {
		return "", err
	}
	cleanup := func(err error) (string, error) {
		os.RemoveAll(tmp)
		return "", err
	}

	if err := copyFile(filepath.Join(p.Root, "go.mod"), filepath.Join(tmp, "go.mod")); err != nil {
		return cleanup(err)
	}
	for _, dir := range []string{"sim", "tools/verify", "tools/attack", "agents/eval"} {
		if err := copyTree(filepath.Join(p.Root, filepath.FromSlash(dir)), filepath.Join(tmp, filepath.FromSlash(dir))); err != nil {
			return cleanup(err)
		}
	}
	if err := copyTree(storeDir, filepath.Join(tmp, "store")); err != nil {
		return cleanup(err)
	}
	if patch != nil {
		if _, err := patch.ApplyToDir(tmp); err != nil {
			return cleanup(err)
		}
	}
	return tmp, nil
}

func buildIn(dir string) (string, error) {
	cmd := exec.Command(findGo(), "build", "./store")
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

func evalIn(dir string, schedulePaths []string) ([]ScheduleResult, error) {
	args := []string{"run", "./agents/eval", "-schedules", strings.Join(schedulePaths, ",")}
	cmd := exec.Command(findGo(), args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("eval failed: %v: %s", err, truncate(stderr.String(), 800))
	}

	var out []ScheduleResult
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r ScheduleResult
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("eval output: %w (%s)", err, truncate(line, 200))
		}
		out = append(out, r)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func findGo() string {
	if path, err := exec.LookPath("go"); err == nil {
		return path
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidate := filepath.Join(home, ".local", "toolchain", "go", "bin", "go")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "go"
}

func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(src, dst)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
