package sim_test

import (
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestTracePreservesZeroIdentityFields(t *testing.T) {
	trace := sim.Trace{
		sim.SendEntry{
			At:   0,
			From: 0,
			To:   0,
			Msg:  map[string]any{"type": "replicate", "op": 0},
		},
		sim.ReadEntry{
			At:    1,
			Node:  0,
			Op:    0,
			Value: "",
			Found: false,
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
