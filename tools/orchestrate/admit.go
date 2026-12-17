package orchestrate

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

func cmdAdmit(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate admit")
	var opts cli.AdmitOptions
	var jsonOut bool
	fs.StringVar(&opts.Proposals, "proposals", "", "proposals directory")
	fs.IntVar(&opts.Generation, "generation", 0, "generation number")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("proposals", opts.Proposals); err != nil {
		return cli.WriteError(ctx, err)
	}
	if opts.Generation <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "missing required flag --generation (must be > 0)"})
	}
	if ctx.Deps.Admit == nil {
		return cli.WriteError(ctx, cli.NotImplemented("orchestrate admit"))
	}
	result, err := ctx.Deps.Admit(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
