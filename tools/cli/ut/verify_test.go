package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/cli/adapters"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	ctx := &cli.Context{
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
	}
	code := cli.Run(ctx, adapters.Commands(), args)
	return code, stdout.String(), stderr.String()
}

func writeSchedule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "schedule.json")
	data := `{
  "seed": 1,
  "nodes": 3,
  "events": [
    { "at": 0, "op": { "id": 1, "client": 1, "kind": "put", "key": "alpha", "value": "2", "to": 0 } },
    { "at": 2, "op": { "id": 2, "client": 1, "kind": "get", "key": "alpha", "to": 1 } }
  ]
}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVerifyRunAndCheckIntegration(t *testing.T) {
	schedulePath := writeSchedule(t)
	tracePath := filepath.Join(t.TempDir(), "trace.jsonl")

	code, stdout, stderr := runCLI(t, "verify", "run", "--schedule", schedulePath, "--out", tracePath, "--json")
	if code != 0 {
		t.Fatalf("verify run exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	var out struct {
		Pass      bool   `json:"pass"`
		Invariant string `json:"invariant"`
		Op        int    `json:"op"`
		TraceLine int    `json:"trace_line"`
		Truncated bool   `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("verify run stdout is not JSON: %v\n%s", err, stdout)
	}
	if out.Pass || out.Invariant != "liveness-floor" || out.Op != 1 || out.TraceLine != 2 || out.Truncated {
		t.Fatalf("unexpected verify run output: %+v", out)
	}

	rawTrace, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatalf("trace file: %v", err)
	}
	if lines := strings.Split(strings.TrimSpace(string(rawTrace)), "\n"); len(lines) != 2 {
		t.Fatalf("trace has %d lines, want 2:\n%s", len(lines), rawTrace)
	}

	code, stdout, stderr = runCLI(t, "verify", "check", "--schedule", schedulePath, "--trace", tracePath, "--json")
	if code != 0 {
		t.Fatalf("verify check exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	var verdict verify.Verdict
	if err := json.Unmarshal([]byte(stdout), &verdict); err != nil {
		t.Fatalf("verify check stdout is not JSON: %v\n%s", err, stdout)
	}
	if verdict.Pass || verdict.Invariant != "liveness-floor" || verdict.Op != 1 || verdict.TraceLine != 2 {
		t.Fatalf("unexpected verify check verdict: %+v", verdict)
	}

	code, _, _ = runCLI(t, "verify", "run", "--schedule", schedulePath, "--json", "--fail-on-violation")
	if code != 1 {
		t.Fatalf("verify run --fail-on-violation exit = %d, want 1", code)
	}
}

func TestVerifyCheckRequiresSchedule(t *testing.T) {
	tracePath := filepath.Join(t.TempDir(), "trace.jsonl")
	if err := os.WriteFile(tracePath, []byte(`{"at":0,"kind":"ack","node":0,"op":1}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runCLI(t, "verify", "check", "--trace", tracePath)
	if code != 2 {
		t.Fatalf("verify check exit = %d, want 2", code)
	}
	if !strings.Contains(stderr, "--schedule") {
		t.Fatalf("stderr = %q, want missing --schedule", stderr)
	}
}

func TestVerifyReplayIntegration(t *testing.T) {
	schedulePath := writeSchedule(t)

	code, stdout, stderr := runCLI(t, "verify", "replay", "--schedule", schedulePath, "--times", "3", "--json")
	if code != 0 {
		t.Fatalf("verify replay exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	var res verify.ReplayResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("verify replay stdout is not JSON: %v\n%s", err, stdout)
	}
	if !res.OK || res.Runs != 3 {
		t.Fatalf("unexpected replay result: %+v", res)
	}

	badPath := filepath.Join(t.TempDir(), "bad.jsonl")
	if err := os.WriteFile(badPath, []byte(`{"at":0,"kind":"accept","node":0,"op":1}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, "verify", "replay", "--schedule", schedulePath, "--times", "2", "--against", badPath, "--json")
	if code != 1 {
		t.Fatalf("verify replay mismatch exit = %d, want 1 (stderr: %s)", code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("verify replay mismatch stdout is not JSON: %v\n%s", err, stdout)
	}
	if res.OK || res.FailedRun != 0 || res.FailedLine != 1 {
		t.Fatalf("unexpected mismatch replay result: %+v", res)
	}
}
