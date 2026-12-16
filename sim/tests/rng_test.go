package sim_test

import (
	"math/rand"
	"reflect"
	"testing"
	"unsafe"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func simRNG(t *testing.T, s *sim.Sim) *rand.Rand {
	t.Helper()
	field := reflect.ValueOf(s).Elem().FieldByName("rng")
	if !field.IsValid() {
		t.Fatal("sim has no rng field")
	}
	return reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Interface().(*rand.Rand)
}

func TestRNGSeededFromScheduleSeed(t *testing.T) {
	const seed int64 = 42
	t.Logf("creating sim with seed=%d", seed)
	s := sim.New(sim.Schedule{Seed: seed, Nodes: 3})
	got := simRNG(t, s)
	want := rand.New(rand.NewSource(seed))

	for i := 0; i < 20; i++ {
		gotV, wantV := got.Int63(), want.Int63()
		if i < 5 {
			t.Logf("draw %d: sim=%d want=%d", i, gotV, wantV)
		}
		if gotV != wantV {
			t.Fatalf("draw %d = %d, want %d", i, gotV, wantV)
		}
	}
	t.Logf("all 20 draws matched reference stream for seed=%d", seed)
}

func TestRNGSameSeedSameStream(t *testing.T) {
	t.Logf("creating two sims with seed=7")
	a := sim.New(sim.Schedule{Seed: 7, Nodes: 3})
	b := sim.New(sim.Schedule{Seed: 7, Nodes: 3})
	aRNG, bRNG := simRNG(t, a), simRNG(t, b)

	for i := 0; i < 20; i++ {
		got, want := aRNG.Int63(), bRNG.Int63()
		if i < 5 {
			t.Logf("draw %d: simA=%d simB=%d", i, got, want)
		}
		if got != want {
			t.Fatalf("draw %d differs between same-seed sims: %d != %d", i, got, want)
		}
	}
	t.Logf("both sims produced identical streams for 20 draws")
}

func TestRNGDifferentSeedsDifferentStreams(t *testing.T) {
	t.Logf("creating simA with seed=1 and simB with seed=2")
	a := sim.New(sim.Schedule{Seed: 1, Nodes: 3})
	b := sim.New(sim.Schedule{Seed: 2, Nodes: 3})
	aRNG, bRNG := simRNG(t, a), simRNG(t, b)

	allSame := true
	for i := 0; i < 8; i++ {
		aV, bV := aRNG.Int63(), bRNG.Int63()
		if i < 5 {
			t.Logf("draw %d: simA=%d simB=%d", i, aV, bV)
		}
		if aV != bV {
			t.Logf("streams diverge at draw %d", i)
			allSame = false
			break
		}
	}
	if allSame {
		t.Fatal("different seeds produced identical RNG streams")
	}
	t.Logf("different seeds produced different streams")
}

func TestRNGStateIsPerSim(t *testing.T) {
	t.Logf("creating two sims with seed=99")
	a := sim.New(sim.Schedule{Seed: 99, Nodes: 3})
	b := sim.New(sim.Schedule{Seed: 99, Nodes: 3})
	aRNG, bRNG := simRNG(t, a), simRNG(t, b)

	advanced := aRNG.Int63()
	t.Logf("advanced simA once: draw=%d", advanced)

	ref := rand.New(rand.NewSource(99))
	got, want := bRNG.Int63(), ref.Int63()
	t.Logf("simB first draw=%d, fresh reference first draw=%d", got, want)
	if got != want {
		t.Fatalf("advancing one sim changed another sim's stream: got %d, want %d", got, want)
	}
	t.Logf("simB was unaffected by advancing simA")
}

	// rng is the simulator's sole source of randomness. It is seeded from
	// Schedule.Seed and is never exposed to the store.
