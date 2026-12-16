package cmd

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/cmd/kintsugi/internal/cli"
)

func cmdVersion(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "version")
	var jsonOut bool
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if ctx.Deps.Version == nil {
		return cli.WriteError(ctx, cli.NotImplemented("version"))
	}
	result, err := ctx.Deps.Version(context.Background())
	return cli.Finish(ctx, jsonOut, result, err)
}
