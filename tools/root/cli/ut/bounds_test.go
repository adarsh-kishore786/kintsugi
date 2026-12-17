package bounds_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	_ "github.com/adarsh-kishore786/kintsugi/tools/attack"
	_ "github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
	_ "github.com/adarsh-kishore786/kintsugi/tools/root"
	"github.com/adarsh-kishore786/kintsugi/tools/root/bounds"
	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
	_ "github.com/adarsh-kishore786/kintsugi/tools/verify"
)

// runCommand executes the CLI against in-memory streams.
func runCommand(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	ctx := &cli.Context{
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
		Deps:   cli.DefaultDeps(),
	}
	code := cli.Run(ctx, args)
	return code, stdout.String(), stderr.String()
}

func TestBoundsJSON(t *testing.T) {
	code, stdout, stderr := runCommand(t, "bounds", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	var got bounds.Bounds
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}
	want := bounds.Current()
	if got.Version != want.Version || got.FingerprintVersion != want.FingerprintVersion {
		t.Errorf("versions drifted: got %s/%s, want %s/%s",
			got.Version, got.FingerprintVersion, want.Version, want.FingerprintVersion)
	}
	if got.Cluster.Nodes != want.Cluster.Nodes {
		t.Errorf("nodes = %d, want %d", got.Cluster.Nodes, want.Cluster.Nodes)
	}
	if got.Schedule != want.Schedule {
		t.Errorf("schedule bounds drifted: got %+v, want %+v", got.Schedule, want.Schedule)
	}
	if got.Admission != want.Admission {
		t.Errorf("admission bounds drifted: got %+v, want %+v", got.Admission, want.Admission)
	}
	if got.Feedback != want.Feedback {
		t.Errorf("feedback bounds drifted: got %+v, want %+v", got.Feedback, want.Feedback)
	}
}

// TestBoundsJSONByteIdentical is the determinism contract for this
// command: repeated runs produce byte-identical output.
func TestBoundsJSONByteIdentical(t *testing.T) {
	_, first, _ := runCommand(t, "bounds", "--json")
	for i := 0; i < 8; i++ {
		_, next, _ := runCommand(t, "bounds", "--json")
		if next != first {
			t.Fatalf("run %d differs:\n%s\n%s", i, first, next)
		}
	}
}

func TestBoundsHuman(t *testing.T) {
	code, stdout, stderr := runCommand(t, "bounds")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if strings.Contains(stdout, "{") {
		t.Errorf("human output should not be JSON: %s", stdout)
	}
	for _, want := range []string{
		"bounds-v1", "fp-v1",
		"delete, get, put",
		"crash, heal, partition, restart",
		"1..200", "0..10000",
		"max suite size      100",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("human output missing %q:\n%s", want, stdout)
		}
	}
}

func TestBoundsFailureModes(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"unknown flag", []string{"bounds", "--foo"}},
		{"bad bool value", []string{"bounds", "--json=maybe"}},
		{"positional arg", []string{"bounds", "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, _ := runCommand(t, tc.args...)
			if code != 2 {
				t.Errorf("exit = %d, want 2 (stdout: %s)", code, stdout)
			}
		})
	}
}

func TestBoundsHelpExitsZero(t *testing.T) {
	code, stdout, _ := runCommand(t, "bounds", "-h")
	if code != 0 {
		t.Errorf("exit = %d, want 0", code)
	}
	if stdout != "" {
		t.Errorf("help should print usage to stderr only, got stdout: %q", stdout)
	}
}

func TestBoundsUnwiredBackend(t *testing.T) {
	var stdout, stderr bytes.Buffer
	ctx := &cli.Context{
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
		Deps:   cli.Deps{}, // zero value: bounds backend nil
	}
	if code := cli.Run(ctx, []string{"bounds"}); code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestBoundsWriteFailureExitsTwo(t *testing.T) {
	for _, args := range [][]string{{"bounds"}, {"bounds", "--json"}} {
		var stderr bytes.Buffer
		ctx := &cli.Context{
			Stdin:  strings.NewReader(""),
			Stdout: failingWriter{},
			Stderr: &stderr,
			Deps:   cli.DefaultDeps(),
		}
		if code := cli.Run(ctx, args); code != 2 {
			t.Errorf("args %v: exit = %d, want 2 (stderr: %s)", args, code, stderr.String())
		}
	}
}

// TestBoundsWritesNothing enforces the write surface: the command must
// not create files anywhere, including the working directory.
func TestBoundsWritesNothing(t *testing.T) {
	tmp := t.TempDir()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(orig) //nolint:errcheck

	runCommand(t, "bounds")
	runCommand(t, "bounds", "--json")

	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("bounds wrote files: %v", names)
	}
}
