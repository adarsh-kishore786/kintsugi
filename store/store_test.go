package store

import "testing"

func TestPutGetRoundTrip(t *testing.T) {
	c := New(3)
	if ok := c.Put("alpha", "1"); !ok {
		t.Fatal("Put not acknowledged")
	}
	v, found := c.Get("alpha")
	if !found || v != "1" {
		t.Fatalf("Get after Put: got (%q, %v), want (\"1\", true)", v, found)
	}
}

func TestDeleteRemovesKey(t *testing.T) {
	c := New(3)
	c.Put("alpha", "1")
	if ok := c.Delete("alpha"); !ok {
		t.Fatal("Delete not acknowledged")
	}
	if _, found := c.Get("alpha"); found {
		t.Fatal("key still present after Delete")
	}
}

func TestDeleteMissingKeyIsNoOp(t *testing.T) {
	c := New(3)
	if ok := c.Delete("ghost"); !ok {
		t.Fatal("delete of a missing key should still be acknowledged")
	}
	if _, found := c.Get("ghost"); found {
		t.Fatal("missing key must not appear after delete")
	}
}

func TestOverwritePut(t *testing.T) {
	c := New(3)
	c.Put("alpha", "1")
	c.Put("alpha", "2")
	if v, _ := c.Get("alpha"); v != "2" {
		t.Fatalf("overwritten key: got %q, want \"2\"", v)
	}
}

// TestReplicasAgree is the v0 baseline invariant: with synchronous
// replication, every replica holds exactly the same data. The day this
// test can fail is the day the store becomes interesting — and the day
// it needs a real protocol.
func TestReplicasAgree(t *testing.T) {
	c := New(3)
	c.Put("alpha", "1")
	c.Put("beta", "2")
	c.Delete("alpha")

	want := c.Node(0).Data
	for _, n := range c.Nodes[1:] {
		if len(n.Data) != len(want) {
			t.Fatalf("node %d diverged: %d entries, want %d", n.ID, len(n.Data), len(want))
		}
		for k, v := range want {
			if got, ok := n.Data[k]; !ok || got != v {
				t.Fatalf("node %d: key %q = %q (found=%v), want %q", n.ID, k, got, ok, v)
			}
		}
	}
}

// Determined by inspection: every operation in v0 is a fixed iteration
// over a slice, no maps are iterated in a decision, no wall clock, no
// randomness. When protocol logic arrives, keep it that way.
func TestNoHiddenNondeterminism(t *testing.T) {
	for i := 0; i < 100; i++ {
		c := New(3)
		c.Put("alpha", "1")
		c.Put("beta", "2")
		c.Delete("alpha")
		v, found := c.Get("beta")
		if !found || v != "2" {
			t.Fatalf("run %d: nondeterministic result", i)
		}
	}
}
