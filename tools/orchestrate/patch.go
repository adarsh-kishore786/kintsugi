package orchestrate

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

func cmdPatch(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate patch")
	var opts cli.PatchOptions
	var jsonOut bool
	fs.StringVar(&opts.Diff, "diff", "", "candidate diff file")
	fs.StringVar(&opts.Suite, "suite", "train", "suite to score against")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("diff", opts.Diff); err != nil {
		return cli.WriteError(ctx, err)
	}
	if ctx.Deps.Patch == nil {
		return cli.WriteError(ctx, cli.NotImplemented("orchestrate patch"))
	}
	result, err := ctx.Deps.Patch(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
