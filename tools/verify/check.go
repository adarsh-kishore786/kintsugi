package verify

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

func cmdCheck(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "verify check")
	var opts cli.CheckOptions
	var jsonOut bool
	fs.StringVar(&opts.Trace, "trace", "", "trace file")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("trace", opts.Trace); err != nil {
		return cli.WriteError(ctx, err)
	}
	if ctx.Deps.Check == nil {
		return cli.WriteError(ctx, cli.NotImplemented("verify check"))
	}
	result, err := ctx.Deps.Check(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
