package verify_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func TestParseTracePreservesFieldsAndZeroValues(t *testing.T) {
	input := strings.Join([]string{
		`{"at":0,"kind":"send","from":0,"to":0,"msg":{"type":"replicate","op":0}}`,
		`{"at":1,"kind":"read","node":0,"op":0,"value":"","found":false}`,
		`{"at":2,"kind":"recover","node":1,"state":{"entries":[]}}`,
	}, "\n")

	trace, err := verify.ParseTrace(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseTrace returned error: %v", err)
	}
	if len(trace) != 3 {
		t.Fatalf("got %d entries, want 3", len(trace))
	}

	first := trace[0]
	if first.Kind != "send" || first.From == nil || *first.From != 0 || first.To == nil || *first.To != 0 {
		t.Fatalf("unexpected first entry: %+v", first)
	}
	if first.Msg["op"] != float64(0) {
		t.Fatalf("msg op = %v, want 0", first.Msg["op"])
	}

	second := trace[1]
	if second.Node == nil || *second.Node != 0 || second.Op == nil || *second.Op != 0 {
		t.Fatalf("unexpected second entry: %+v", second)
	}
	if second.Value == nil || *second.Value != "" || second.Found == nil || *second.Found {
		t.Fatalf("unexpected second read fields: %+v", second)
	}

	third := trace[2]
	if third.State == nil {
		t.Fatalf("third entry state was not decoded: %+v", third)
	}
}

func TestParseTraceRejectsMalformedLines(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "invalid json",
			input: "{\"at\":0,\"kind\":\"ack\"}\n{not json\n",
			want:  "line 2",
		},
		{
			name:  "missing kind",
			input: "{\"at\":0}\n",
			want:  "line 1: missing kind",
		},
		{
			name:  "empty line",
			input: "{\"at\":0,\"kind\":\"ack\"}\n\n{\"at\":1,\"kind\":\"ack\"}\n",
			want:  "line 2: empty trace entry",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := verify.ParseTrace(strings.NewReader(tc.input))
			if err == nil {
				t.Fatal("ParseTrace accepted invalid input")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

func TestLoadTrace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trace.jsonl")
	data := []byte(`{"at":0,"kind":"ack","node":0,"op":1}` + "\n")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write trace: %v", err)
	}

	trace, err := verify.LoadTrace(path)
	if err != nil {
		t.Fatalf("LoadTrace returned error: %v", err)
	}
	if len(trace) != 1 || trace[0].Kind != "ack" {
		t.Fatalf("unexpected trace: %+v", trace)
	}

	if _, err := verify.LoadTrace(filepath.Join(dir, "missing.jsonl")); err == nil {
		t.Fatal("LoadTrace accepted a missing file")
	}
}

func TestVerdictJSONShape(t *testing.T) {
	pass, err := json.Marshal(verify.Verdict{Pass: true})
	if err != nil {
		t.Fatal(err)
	}
	if string(pass) != `{"pass":true}` {
		t.Fatalf("passing verdict = %s, want {\"pass\":true}", pass)
	}

	fail, err := json.Marshal(verify.Verdict{
		Pass:      false,
		Invariant: "no-lost-acknowledged-write",
		Op:        3,
		TraceLine: 16,
		Detail:    "put alpha=2 acked at line 13; read at line 16 returned miss",
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(fail)
	for _, want := range []string{
		`"pass":false`,
		`"invariant":"no-lost-acknowledged-write"`,
		`"op":3`,
		`"trace_line":16`,
		`"detail":"put alpha=2 acked at line 13; read at line 16 returned miss"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("failing verdict missing %s: %s", want, text)
		}
	}
	if strings.Contains(text, "traceLine") {
		t.Errorf("verdict uses wrong trace line key: %s", text)
	}
}
