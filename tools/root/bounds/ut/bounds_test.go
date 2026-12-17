package bounds_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/tools/root/bounds"
)

func TestCurrentIsValid(t *testing.T) {
	if err := bounds.Current().Validate(); err != nil {
		t.Fatalf("Current is not a valid bounds set: %v", err)
	}
}

// TestPinnedValues guards the values other packages and the research
// docs reason about. Changing one of these is a contract change: bump
// bounds.Version in the same commit and update the affected callers.
func TestPinnedValues(t *testing.T) {
	b := bounds.Current()
	if b.Version != "bounds-v2" {
		t.Errorf("Version = %q, want bounds-v2 (bump it if values changed)", b.Version)
	}
	if b.FingerprintVersion != "fp-v1" {
		t.Errorf("FingerprintVersion = %q, want fp-v1", b.FingerprintVersion)
	}
	if b.Cluster.Nodes != 3 {
		t.Errorf("Cluster.Nodes = %d, want 3", b.Cluster.Nodes)
	}
	if b.Schedule.MaxEvents != 200 || b.Schedule.TickMax != 10000 {
		t.Errorf("schedule size bounds drifted: %+v", b.Schedule)
	}
	if b.Schedule.MinCleanWindowTicks <= 0 {
		t.Errorf("MinCleanWindowTicks = %d, want > 0", b.Schedule.MinCleanWindowTicks)
	}
	if b.Admission.MaxAdmissionsPerGeneration > b.Admission.MaxSuiteSize {
		t.Errorf("per-generation quota %d exceeds suite ceiling %d",
			b.Admission.MaxAdmissionsPerGeneration, b.Admission.MaxSuiteSize)
	}
	if b.Feedback.MaxNewAtoms != 32 {
		t.Errorf("MaxNewAtoms = %d, want 32 (loop.md R7 cap)", b.Feedback.MaxNewAtoms)
	}
}

func TestKindSetsSortedAndUnique(t *testing.T) {
	for name, kinds := range map[string][]string{
		"op_kinds":    bounds.Current().Cluster.OpKinds,
		"fault_kinds": bounds.Current().Cluster.FaultKinds,
	} {
		for i := 1; i < len(kinds); i++ {
			if kinds[i] <= kinds[i-1] {
				t.Errorf("%s not sorted+unique at %q: %v", name, kinds[i], kinds)
			}
		}
	}
}

// TestJSONDeterministic verifies the determinism contract: repeated
// marshals are byte-identical, and the field order is the struct order.
func TestJSONDeterministic(t *testing.T) {
	first, err := json.Marshal(bounds.Current())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 16; i++ {
		next, err := json.Marshal(bounds.Current())
		if err != nil {
			t.Fatal(err)
		}
		if string(next) != string(first) {
			t.Fatalf("marshal is not deterministic:\n%s\n%s", first, next)
		}
	}
	// Field order is contract: version first, then fingerprint version.
	if !strings.HasPrefix(string(first), `{"version":`) {
		t.Errorf("unexpected JSON field order: %s", first)
	}
}

func TestValidateRejectsInvalidSets(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*bounds.Bounds)
		want   string // substring of the error message
	}{
		{
			name:   "empty version",
			mutate: func(b *bounds.Bounds) { b.Version = "" },
			want:   "version is empty",
		},
		{
			name:   "zero nodes",
			mutate: func(b *bounds.Bounds) { b.Cluster.Nodes = 0 },
			want:   "cluster.nodes",
		},
		{
			name: "unsorted op kinds",
			mutate: func(b *bounds.Bounds) {
				b.Cluster.OpKinds = []string{"put", "get", "delete"}
			},
			want: "cluster.op_kinds",
		},
		{
			name: "duplicate fault kinds",
			mutate: func(b *bounds.Bounds) {
				b.Cluster.FaultKinds = []string{"crash", "crash"}
			},
			want: "cluster.fault_kinds",
		},
		{
			name:   "inverted range",
			mutate: func(b *bounds.Bounds) { b.Cluster.KeyLen = bounds.Range{Min: 64, Max: 1} },
			want:   "cluster.key_len",
		},
		{
			name:   "negative range min",
			mutate: func(b *bounds.Bounds) { b.Cluster.KeyLen = bounds.Range{Min: -5, Max: 64} },
			want:   "cluster.key_len.min",
		},
		{
			name:   "zero client id min",
			mutate: func(b *bounds.Bounds) { b.Cluster.ClientID = bounds.Range{Min: 0, Max: 100} },
			want:   "cluster.client_id.min",
		},
		{
			name:   "min ops above min events",
			mutate: func(b *bounds.Bounds) { b.Schedule.MinEvents = 0 },
			want:   "min_ops",
		},
		{
			name:   "zero clean window",
			mutate: func(b *bounds.Bounds) { b.Schedule.MinCleanWindowTicks = 0 },
			want:   "min_clean_window_ticks",
		},
		{
			name:   "max events below min events",
			mutate: func(b *bounds.Bounds) { b.Schedule.MaxEvents = 0 },
			want:   "max_events",
		},
		{
			name:   "min ops zero",
			mutate: func(b *bounds.Bounds) { b.Schedule.MinOps = 0 },
			want:   "schedule.min_ops",
		},
		{
			name:   "inverted ticks",
			mutate: func(b *bounds.Bounds) { b.Schedule.TickMin, b.Schedule.TickMax = 100, 0 },
			want:   "tick",
		},
		{
			name:   "negative clean window",
			mutate: func(b *bounds.Bounds) { b.Schedule.MinCleanWindowTicks = -1 },
			want:   "min_clean_window_ticks",
		},
		{
			name:   "quota above ceiling",
			mutate: func(b *bounds.Bounds) { b.Admission.MaxAdmissionsPerGeneration = 1000 },
			want:   "max_suite_size",
		},
		{
			name:   "bad quota semantics",
			mutate: func(b *bounds.Bounds) { b.Admission.QuotaCounts = "sometimes" },
			want:   "quota_counts",
		},
		{
			name:   "negative new atoms",
			mutate: func(b *bounds.Bounds) { b.Feedback.MaxNewAtoms = -1 },
			want:   "max_new_atoms",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := bounds.Current()
			tc.mutate(&b)
			err := b.Validate()
			if err == nil {
				t.Fatalf("Validate accepted an invalid set")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

func TestKindMembership(t *testing.T) {
	b := bounds.Current()
	if !b.HasOpKind("put") || !b.HasOpKind("get") || !b.HasOpKind("delete") {
		t.Error("op kind membership missing a contract kind")
	}
	for _, k := range []string{"crash", "delay", "drop", "duplicate", "heal", "partition", "reorder", "restart"} {
		if !b.HasFaultKind(k) {
			t.Errorf("fault kind %q missing", k)
		}
	}
	for _, k := range []string{"", "PUT", "crash ", "bogus"} {
		if b.HasOpKind(k) {
			t.Errorf("HasOpKind(%q) = true, want false", k)
		}
		if b.HasFaultKind(k) {
			t.Errorf("HasFaultKind(%q) = true, want false", k)
		}
	}
}

// TestCurrentReturnsDeepCopy verifies callers cannot mutate the global
// bounds definition through the returned snapshot.
func TestCurrentReturnsDeepCopy(t *testing.T) {
	b := bounds.Current()
	b.Cluster.OpKinds[0] = "MUTATED"
	b.Cluster.FaultKinds[0] = "MUTATED"

	again := bounds.Current()
	if again.Cluster.OpKinds[0] == "MUTATED" || again.Cluster.FaultKinds[0] == "MUTATED" {
		t.Fatal("mutating a Current() snapshot leaked into the global definition")
	}
}
