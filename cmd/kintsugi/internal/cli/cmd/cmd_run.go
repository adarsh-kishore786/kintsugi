package cmd

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/cmd/kintsugi/internal/cli"
)

func cmdRun(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "run")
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
		return cli.WriteError(ctx, cli.NotImplemented("run"))
	}
	result, err := ctx.Deps.Run(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
