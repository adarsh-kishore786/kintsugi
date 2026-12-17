package sim_test

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func TestDifferentialRandomSchedules(t *testing.T) {
	rng := rand.New(rand.NewSource(12345))
	for i := 0; i < 100; i++ {
		schedule := randomSchedule(rng)
		trace := sim.NewWithStepper(schedule, func() sim.Stepper { return newContractStore(schedule.Nodes) }).Run()
		diff := semanticTraceDiff(schedule, func() sim.Stepper {
			return newContractStore(schedule.Nodes)
		}, trace, sim.MaxProcessedEvents)
		if diff != "" {
			t.Fatalf("case %d mismatch for schedule %+v\n%s", i, schedule, diff)
		}
	}
}

func randomSchedule(rng *rand.Rand) sim.Schedule {
	schedule := sim.Schedule{
		Seed:  rng.Int63(),
		Nodes: 3,
	}

	count := 1 + rng.Intn(12)
	tick := int64(0)
	for i := 0; i < count; i++ {
		tick += int64(rng.Intn(4))

		if rng.Intn(100) < 60 {
			kind := []string{"put", "get", "delete"}[rng.Intn(3)]
			op := &sim.Op{
				ID:     i + 1,
				Client: 1 + rng.Intn(2),
				Kind:   kind,
				Key:    fmt.Sprintf("k%d", rng.Intn(4)),
				To:     rng.Intn(schedule.Nodes),
			}
			if kind == "put" {
				op.Value = fmt.Sprintf("v%d", rng.Intn(5))
			}
			schedule.Events = append(schedule.Events, sim.Event{At: tick, Op: op})
			continue
		}

		faultKind := []string{
			"crash", "restart", "partition", "heal",
			"delay", "drop", "duplicate", "reorder",
		}[rng.Intn(8)]
		fault := &sim.Fault{Kind: faultKind}
		switch faultKind {
		case "crash", "restart":
			fault.Node = rng.Intn(schedule.Nodes)
		default:
			fault.A = rng.Intn(schedule.Nodes)
			fault.B = rng.Intn(schedule.Nodes)
			if fault.A == fault.B {
				fault.B = (fault.B + 1) % schedule.Nodes
			}
			if faultKind == "delay" {
				fault.Ticks = int64(1 + rng.Intn(3))
			}
		}
		schedule.Events = append(schedule.Events, sim.Event{At: tick, Fault: fault})
	}
	return schedule
}
