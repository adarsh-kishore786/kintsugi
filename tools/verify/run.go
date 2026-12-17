package verify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

// RunResult is the result of running one schedule against a store and
// checking the resulting trace.
type RunResult struct {
	Trace     Trace
	Verdict   Verdict
	Truncated bool
}

// Run executes schedule against the compiled-in store (when storeDir is
// empty) or against the Go package at storeDir (via a temporary module),
// then checks the trace.
func Run(schedule sim.Schedule, storeDir string) (RunResult, error) {
	if storeDir == "" {
		return runInProcess(schedule)
	}
	return runStoreDir(schedule, storeDir)
}

func runInProcess(schedule sim.Schedule) (RunResult, error) {
	s := sim.New(schedule)
	rawTrace := s.Run()
	trace, err := traceFromSim(rawTrace)
	if err != nil {
		return RunResult{}, err
	}
	return RunResult{
		Trace:     trace,
		Verdict:   Check(schedule, trace),
		Truncated: s.Truncated,
	}, nil
}

func traceFromSim(raw sim.Trace) (Trace, error) {
	data, err := raw.JSONL()
	if err != nil {
		return nil, fmt.Errorf("encode trace: %w", err)
	}
	return ParseTrace(bytes.NewReader(data))
}

type runnerOutput struct {
	Trace     string `json:"trace"`
	Truncated bool   `json:"truncated"`
}

func runStoreDir(schedule sim.Schedule, storeDir string) (RunResult, error) {
	root, err := moduleRoot()
	if err != nil {
		return RunResult{}, err
	}
	storeDir, err = filepath.Abs(storeDir)
	if err != nil {
		return RunResult{}, err
	}

	tmp, err := os.MkdirTemp("", "kintsugi-verify-")
	if err != nil {
		return RunResult{}, err
	}
	defer os.RemoveAll(tmp)

	if err := copyFile(filepath.Join(root, "go.mod"), filepath.Join(tmp, "go.mod")); err != nil {
		return RunResult{}, err
	}
	for _, rel := range []string{"sim", "tools/verify/runner"} {
		if err := copyTree(filepath.Join(root, filepath.FromSlash(rel)), filepath.Join(tmp, filepath.FromSlash(rel))); err != nil {
			return RunResult{}, err
		}
	}
	if err := copyTree(storeDir, filepath.Join(tmp, "store")); err != nil {
		return RunResult{}, err
	}

	rawSchedule, err := json.Marshal(schedule)
	if err != nil {
		return RunResult{}, fmt.Errorf("encode schedule: %w", err)
	}

	cmd := exec.Command(findGo(), "run", "./tools/verify/runner")
	cmd.Dir = tmp
	cmd.Stdin = bytes.NewReader(rawSchedule)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return RunResult{}, fmt.Errorf("run store: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	var out runnerOutput
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return RunResult{}, fmt.Errorf("decode runner output: %w", err)
	}
	trace, err := ParseTrace(strings.NewReader(out.Trace))
	if err != nil {
		return RunResult{}, fmt.Errorf("parse runner trace: %w", err)
	}
	return RunResult{
		Trace:     trace,
		Verdict:   Check(schedule, trace),
		Truncated: out.Truncated,
	}, nil
}

func moduleRoot() (string, error) {
	if _, file, _, ok := runtime.Caller(0); ok {
		dir := filepath.Dir(file)
		for i := 0; i < 5; i++ {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return dir, nil
			}
			dir = filepath.Dir(dir)
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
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
