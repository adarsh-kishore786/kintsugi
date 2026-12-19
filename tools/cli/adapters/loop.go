package adapters

import (
	"fmt"

	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
)

func Loop(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate loop")
	var healConcurrency, attackFanout int
	var budget, admission string
	var attackRate float64
	var jsonOut bool
	fs.IntVar(&healConcurrency, "heal-concurrency", 1, "heal fan-out concurrency")
	fs.IntVar(&attackFanout, "attack-fanout", 3, "attack agents dispatched per live generation")
	fs.StringVar(&budget, "budget", "", "budget (generation count, e.g. 3 or generations=3)")
	fs.StringVar(&admission, "admission", "live", "admission mode (frozen|bank|live)")
	fs.Float64Var(&attackRate, "attack-rate", 0, "attack proposal rate")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if healConcurrency <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --heal-concurrency must be > 0"})
	}
	if attackFanout <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --attack-fanout must be > 0"})
	}
	switch admission {
	case "frozen", "bank", "live":
	default:
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --admission must be frozen|bank|live"})
	}

	res, err := orchestrate.Loop(orchestrate.LoopOptions{
		Root:            ".",
		HealConcurrency: healConcurrency,
		Budget:          budget,
		Admission:       admission,
		AttackRate:      attackRate,
		AttackFanout:    attackFanout,
	})
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if jsonOut {
		if err := cli.WriteJSON(ctx, res); err != nil {
			return cli.WriteError(ctx, err)
		}
		return 0
	}
	for _, gen := range res.Generations {
		fmt.Fprintf(ctx.Stdout, "generation %d: %d/%d passed, %d failure(s), %d cluster(s)\n",
			gen.Generation, gen.PassedBefore, gen.Total, gen.Failures, len(gen.Clusters))
		if gen.PatchAccepted {
			fmt.Fprintf(ctx.Stdout, "  merged patch %s (%d/%d after)\n", gen.PatchDiffHash, gen.PassedAfter, gen.Total)
		}
		if len(gen.Admitted) > 0 {
			fmt.Fprintf(ctx.Stdout, "  admitted %d schedule(s)\n", len(gen.Admitted))
		}
		if gen.StopReason != "" {
			fmt.Fprintf(ctx.Stdout, "  %s\n", gen.StopReason)
		}
	}
	return 0
}
