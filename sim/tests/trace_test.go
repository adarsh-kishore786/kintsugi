package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestTracePreservesZeroIdentityFields(t *testing.T) {
	trace := sim.Trace{
		{
			At:   0,
			Kind: "send",
			From: intPtr(0),
			To:   intPtr(0),
			Msg:  map[string]any{"type": "replicate", "op": 0},
		},
		{
			At:    1,
			Kind:  "read",
			Node:  intPtr(0),
			Op:    intPtr(0),
			Value: stringPtr(""),
			Found: boolPtr(false),
		},
	}

	got, err := trace.JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}
	text := string(got)
	for _, want := range []string{
		`"from":0`,
		`"to":0`,
		`"node":0`,
		`"op":0`,
		`"value":""`,
		`"found":false`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("JSONL missing %s:\n%s", want, text)
		}
	}
}
