package attack

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

func cmdValidate(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "attack validate")
	var opts cli.ValidateOptions
	var jsonOut bool
	fs.StringVar(&opts.Proposal, "proposal", "", "proposal file, directory, or stdin")
	fs.IntVar(&opts.Generation, "generation", 0, "optional generation for the quota check")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("proposal", opts.Proposal); err != nil {
		return cli.WriteError(ctx, err)
	}
	if ctx.Deps.Validate == nil {
		return cli.WriteError(ctx, cli.NotImplemented("attack validate"))
	}
	result, err := ctx.Deps.Validate(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
