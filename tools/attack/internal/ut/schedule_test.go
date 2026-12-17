package internal_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack/internal"
)

func testSchedule() sim.Schedule {
	return sim.Schedule{
		Seed:  1,
		Nodes: 3,
		Events: []sim.Event{
			{At: 0, Op: &sim.Op{ID: 1, Client: 1, Kind: "put", Key: "k", Value: "v", To: 0}},
			{At: 20, Op: &sim.Op{ID: 2, Client: 1, Kind: "get", Key: "k", To: 1}},
		},
	}
}

func TestCanonicalHashIgnoresEventFileOrderAcrossTicks(t *testing.T) {
	a := testSchedule()
	b := testSchedule()
	b.Events[0], b.Events[1] = b.Events[1], b.Events[0]

	ha, err := internal.ContentHash(a)
	if err != nil {
		t.Fatal(err)
	}
	hb, err := internal.ContentHash(b)
	if err != nil {
		t.Fatal(err)
	}
	if ha != hb {
		t.Fatalf("hashes differ for same canonical schedule: %s vs %s", ha, hb)
	}
}

func TestDedupAgainstExistingAndBatch(t *testing.T) {
	s := testSchedule()
	h, err := internal.ContentHash(s)
	if err != nil {
		t.Fatal(err)
	}

	other := testSchedule()
	other.Seed = 2

	res, err := internal.Dedup([]sim.Schedule{s, other, s}, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Kept) != 2 || len(res.Hashes) != 2 || len(res.Duplicates) != 1 {
		t.Fatalf("unexpected batch dedup: %+v", res)
	}

	res, err = internal.Dedup([]sim.Schedule{s}, map[string]bool{h: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Kept) != 0 || len(res.Duplicates) != 1 {
		t.Fatalf("unexpected existing dedup: %+v", res)
	}
}

func TestHasQualifyingCleanWindow(t *testing.T) {
	if !internal.HasQualifyingCleanWindow(testSchedule(), 10) {
		t.Fatal("valid clean window not detected")
	}

	short := testSchedule()
	short.Events[1].At = 5
	if internal.HasQualifyingCleanWindow(short, 10) {
		t.Fatal("short clean window accepted")
	}
}
