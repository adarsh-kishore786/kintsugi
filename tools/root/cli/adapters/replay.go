package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"

func Replay(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "verify replay")
	var schedule, against string
	var times int
	var jsonOut bool
	fs.StringVar(&schedule, "schedule", "", "schedule file")
	fs.IntVar(&times, "times", 100, "number of in-process replays")
	fs.StringVar(&against, "against", "", "stored trace to compare against")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if err := core.RequireFlag("schedule", schedule); err != nil {
		return core.WriteError(ctx, err)
	}
	if times <= 0 {
		return core.WriteError(ctx, &core.ExitError{Code: 2, Msg: "flag --times must be > 0"})
	}
	return core.WriteError(ctx, core.NotImplemented("verify replay"))
}
