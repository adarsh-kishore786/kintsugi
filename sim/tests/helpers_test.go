package sim_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func intPtr(v int) *int          { return &v }
func int64Ptr(v int64) *int64    { return &v }
func boolPtr(v bool) *bool       { return &v }
func stringPtr(v string) *string { return &v }

func assertTraceJSONL(t *testing.T, got sim.Trace, want string) {
	t.Helper()
	data, err := got.JSONL()
	if err != nil {
		t.Fatalf("JSONL returned error: %v", err)
	}
	if want == "" {
		if len(data) != 0 {
			t.Fatalf("expected empty trace, got:\n%s", data)
		}
		return
	}
	if !tracesEqual(t, string(data), want) {
		t.Fatalf("trace mismatch\n got:\n%s\nwant:\n%s", data, want)
	}
}
