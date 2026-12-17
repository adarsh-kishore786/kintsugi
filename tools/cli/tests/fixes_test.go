package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/cli/adapters"
)

func writeValidSchedule(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "valid.json")
	data := `{
  "seed": 1,
  "nodes": 3,
  "events": [
    { "at": 0, "op": { "id": 1, "client": 1, "kind": "put", "key": "alpha", "value": "2", "to": 0 } },
    { "at": 12, "op": { "id": 2, "client": 1, "kind": "get", "key": "alpha", "to": 1 } }
  ]
}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runCLIWithStdin(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	ctx := &cli.Context{
		Stdin:  strings.NewReader(stdin),
		Stdout: &stdout,
		Stderr: &stderr,
	}
	code := cli.Run(ctx, adapters.Commands(), args)
	return code, stdout.String(), stderr.String()
}

func TestVerifyRunRefusesToOverwriteTrace(t *testing.T) {
	schedulePath := writeSchedule(t)
	tracePath := filepath.Join(t.TempDir(), "trace.jsonl")

	code, _, stderr := runCLI(t, "verify", "run", "--schedule", schedulePath, "--out", tracePath)
	if code != 0 {
		t.Fatalf("first verify run exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	original, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}

	code, _, stderr = runCLI(t, "verify", "run", "--schedule", schedulePath, "--out", tracePath)
	if code != 2 {
		t.Fatalf("overwrite exit = %d, want 2 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stderr, "overwrite") {
		t.Fatalf("stderr = %q, want overwrite refusal", stderr)
	}
	after, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, after) {
		t.Fatalf("existing trace was modified")
	}
}

func TestVerifyRunResolvesScheduleID(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll(filepath.Join("suites", "train"), 0o755); err != nil {
		t.Fatal(err)
	}
	sched := sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "alpha", Value: "2", To: 0}},
			{At: 12, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "alpha", To: 1}},
		},
	}
	raw, err := json.Marshal(sched)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := attack.ContentHash(sched)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("suites", "train", hash+".json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, "verify", "run", "--schedule", hash, "--json")
	if code != 0 {
		t.Fatalf("verify run by id exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	var out struct {
		Pass bool `json:"pass"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout not JSON: %v\n%s", err, stdout)
	}
}

func TestAttackValidateFileStdinAndDir(t *testing.T) {
	dir := t.TempDir()
	validPath := writeValidSchedule(t, dir)

	code, stdout, stderr := runCLI(t, "attack", "validate", "--proposal", validPath, "--json")
	if code != 0 {
		t.Fatalf("validate valid exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	var decision attack.Decision
	if err := json.Unmarshal([]byte(stdout), &decision); err != nil {
		t.Fatalf("stdout not JSON: %v\n%s", err, stdout)
	}
	if !decision.Valid {
		t.Fatalf("valid schedule rejected: %+v", decision)
	}

	raw, err := os.ReadFile(validPath)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := `{"hypothesis":"x","targeted_invariant":"liveness-floor","schedule":` + string(raw) + `}`
	code, stdout, stderr = runCLIWithStdin(t, wrapped, "attack", "validate", "--proposal", "stdin", "--json")
	if code != 0 {
		t.Fatalf("validate stdin exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &decision); err != nil || !decision.Valid {
		t.Fatalf("stdin decision = %+v, err=%v", decision, err)
	}

	badPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badPath, []byte(`{"seed":1,"nodes":5,"events":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, "attack", "validate", "--proposal", badPath, "--json")
	if code != 1 {
		t.Fatalf("validate invalid exit = %d, want 1 (stderr: %s)", code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &decision); err != nil || decision.Valid {
		t.Fatalf("invalid decision = %+v, err=%v", decision, err)
	}
	if len(decision.Codes) == 0 || decision.Codes[0] != "events_too_few" {
		t.Fatalf("codes = %v, want sorted codes starting events_too_few", decision.Codes)
	}

	malformed := filepath.Join(dir, "malformed.json")
	if err := os.WriteFile(malformed, []byte(`{bad`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, _ = runCLI(t, "attack", "validate", "--proposal", malformed)
	if code != 2 {
		t.Fatalf("malformed proposal exit = %d, want 2", code)
	}

	dirPath := filepath.Join(dir, "batch")
	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirPath, "a.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirPath, "b.json"), []byte(`{"seed":1,"nodes":5,"events":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, "attack", "validate", "--proposal", dirPath, "--json")
	if code != 1 {
		t.Fatalf("validate dir exit = %d, want 1 (stderr: %s)", code, stderr)
	}
	var entries []attack.Decision
	if err := json.Unmarshal([]byte(stdout), &entries); err != nil {
		t.Fatalf("dir stdout not JSON array: %v\n%s", err, stdout)
	}
	if len(entries) != 2 || !entries[0].Valid || entries[1].Valid {
		t.Fatalf("dir decisions = %+v", entries)
	}
}

func TestVerifyReplayJSONUsesLowercaseKeys(t *testing.T) {
	schedulePath := writeSchedule(t)
	code, stdout, stderr := runCLI(t, "verify", "replay", "--schedule", schedulePath, "--times", "2", "--json")
	if code != 0 {
		t.Fatalf("replay exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if strings.Contains(stdout, `"OK"`) || strings.Contains(stdout, `"Runs"`) {
		t.Fatalf("replay JSON still has uppercase keys:\n%s", stdout)
	}
	if !strings.Contains(stdout, `"ok": true`) || !strings.Contains(stdout, `"runs": 2`) {
		t.Fatalf("unexpected replay JSON:\n%s", stdout)
	}
}
