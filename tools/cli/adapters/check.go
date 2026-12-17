package adapters

import (
	"fmt"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func Check(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "verify check")
	var schedulePath, tracePath string
	var jsonOut bool
	fs.StringVar(&schedulePath, "schedule", "", "schedule file")
	fs.StringVar(&tracePath, "trace", "", "trace file")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("schedule", schedulePath); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("trace", tracePath); err != nil {
		return cli.WriteError(ctx, err)
	}

	schedule, err := sim.LoadSchedule(schedulePath)
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	trace, err := verify.LoadTrace(tracePath)
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	verdict := verify.Check(schedule, trace)
	if jsonOut {
		if err := cli.WriteJSON(ctx, verdict); err != nil {
			return cli.WriteError(ctx, err)
		}
	} else {
		fmt.Fprintln(ctx.Stdout, formatVerdict(verdict, false))
	}
	return 0
}
