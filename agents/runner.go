package main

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
)

// scheduleResult is one verdict from the evaluator (agents/eval).
type scheduleResult struct {
	Schedule  string   `json:"schedule"`
	Seed      int64    `json:"seed"`
	Pass      bool     `json:"pass"`
	Invariant string   `json:"invariant,omitempty"`
	Op        int      `json:"op,omitempty"`
	TraceLine int      `json:"traceLine,omitempty"`
	Detail    string   `json:"detail,omitempty"`
	Prefix    []string `json:"prefix,omitempty"`
}

type candidateOutcome struct {
	ApplyOK         bool
	CompileOK       bool
	TargetPass      bool
	Results         []scheduleResult
	SuitePassed     int
	SuiteTotal      int
	RejectionReason string
	Detail          string
	ApplyMs         int64
	BuildMs         int64
	VerifyMs        int64
}

// evaluateCurrent runs the full suite against the store currently on disk.
func evaluateCurrent(root string, suitePaths []string) ([]scheduleResult, int64, error) {
	tmp, err := prepareTempCopy(root, nil)
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(tmp)

	start := time.Now()
	results, err := evalIn(tmp, suitePaths)
	if err != nil {
		return nil, 0, err
	}
	return results, time.Since(start).Milliseconds(), nil
}

// evaluateCandidate runs the evaluation cascade for one candidate patch:
//
//	stage 1: apply patch + go build          (cheap)
//	stage 2: replay the target failing seed  (one schedule)
//	stage 3: full train suite                (expensive)
//
// It stops at the first stage that fails. Acceptance (regression gate,
// improvement check) is decided by the caller using the returned results.
func evaluateCandidate(root string, suitePaths []string, targetPath string, p *patch) (candidateOutcome, error) {
	var out candidateOutcome
	out.SuiteTotal = len(suitePaths)

	applyStart := time.Now()
	tmp, err := prepareTempCopy(root, p)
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

	// Stage 2: target seed.
	verifyStart := time.Now()
	targetResults, err := evalIn(tmp, []string{targetPath})
	if err != nil {
		return out, err
	}
	if len(targetResults) != 1 {
		return out, fmt.Errorf("candidate: target eval returned %d results", len(targetResults))
	}
	out.TargetPass = targetResults[0].Pass
	if !out.TargetPass {
		out.VerifyMs = time.Since(verifyStart).Milliseconds()
		out.RejectionReason = "target_seed_fail"
		out.Detail = fmt.Sprintf("%s: %s", targetResults[0].Invariant, targetResults[0].Detail)
		return out, nil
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

// prepareTempCopy copies the pieces needed to build and run the evaluator
// into a temp directory and optionally applies a patch to store/.
func prepareTempCopy(root string, p *patch) (string, error) {
	tmp, err := os.MkdirTemp("", "kintsugi-eval-")
	if err != nil {
		return "", err
	}
	cleanup := func(err error) (string, error) {
		os.RemoveAll(tmp)
		return "", err
	}

	if err := copyFile(filepath.Join(root, "go.mod"), filepath.Join(tmp, "go.mod")); err != nil {
		return cleanup(err)
	}
	for _, dir := range []string{"sim", "store", "agents/devcheck", "agents/eval"} {
		if err := copyTree(filepath.Join(root, filepath.FromSlash(dir)), filepath.Join(tmp, filepath.FromSlash(dir))); err != nil {
			return cleanup(err)
		}
	}
	if p != nil {
		if _, err := p.applyToDir(tmp); err != nil {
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

func evalIn(dir string, schedulePaths []string) ([]scheduleResult, error) {
	args := append([]string{"run", "./agents/eval", "-schedules", strings.Join(schedulePaths, ",")}, nil...)
	cmd := exec.Command(findGo(), args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("eval failed: %v: %s", err, truncate(stderr.String(), 800))
	}

	var out []scheduleResult
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r scheduleResult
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
