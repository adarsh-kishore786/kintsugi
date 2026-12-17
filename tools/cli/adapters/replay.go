package adapters

import (
	"fmt"
	"os"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func Replay(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "verify replay")
	var schedulePath, against string
	var times int
	var jsonOut bool
	fs.StringVar(&schedulePath, "schedule", "", "schedule file")
	fs.IntVar(&times, "times", 100, "number of in-process replays")
	fs.StringVar(&against, "against", "", "stored trace to compare against")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("schedule", schedulePath); err != nil {
		return cli.WriteError(ctx, err)
	}
	if times <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --times must be > 0"})
	}

	schedule, err := sim.LoadSchedule(schedulePath)
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	var againstBytes []byte
	if against != "" {
		againstBytes, err = os.ReadFile(against)
		if err != nil {
			return cli.WriteError(ctx, err)
		}
	}
	res, err := verify.Replay(schedule, times, againstBytes)
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if jsonOut {
		if err := cli.WriteJSON(ctx, res); err != nil {
			return cli.WriteError(ctx, err)
		}
	} else if res.OK {
		fmt.Fprintf(ctx.Stdout, "OK runs=%d\n", res.Runs)
	} else {
		fmt.Fprintf(ctx.Stdout, "FAIL runs=%d failed_run=%d failed_line=%d: %s\n",
			res.Runs, res.FailedRun, res.FailedLine, res.Detail)
	}
	if !res.OK {
		return 1
	}
	return 0
}
