package verify

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

func cmdRun(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "verify run")
	var opts cli.RunOptions
	var jsonOut bool
	fs.StringVar(&opts.Schedule, "schedule", "", "schedule file or id")
	fs.StringVar(&opts.Store, "store", "", "store directory")
	fs.BoolVar(&opts.FailOnViolation, "fail-on-violation", false, "exit 1 when the verdict fails")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("schedule", opts.Schedule); err != nil {
		return cli.WriteError(ctx, err)
	}
	if ctx.Deps.Run == nil {
		return cli.WriteError(ctx, cli.NotImplemented("verify run"))
	}
	result, err := ctx.Deps.Run(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
