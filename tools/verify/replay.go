package verify

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

func cmdReplay(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "verify replay")
	var opts cli.ReplayOptions
	var jsonOut bool
	fs.StringVar(&opts.Schedule, "schedule", "", "schedule file")
	fs.IntVar(&opts.Times, "times", 100, "number of in-process replays")
	fs.StringVar(&opts.Against, "against", "", "stored trace to compare against")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("schedule", opts.Schedule); err != nil {
		return cli.WriteError(ctx, err)
	}
	if opts.Times <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --times must be > 0"})
	}
	if ctx.Deps.Replay == nil {
		return cli.WriteError(ctx, cli.NotImplemented("verify replay"))
	}
	result, err := ctx.Deps.Replay(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
