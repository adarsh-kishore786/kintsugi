package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func cmdAdmit(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate admit")
	var proposals string
	var generation int
	var jsonOut bool
	fs.StringVar(&proposals, "proposals", "", "proposals directory")
	fs.IntVar(&generation, "generation", 0, "generation number")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("proposals", proposals); err != nil {
		return cli.WriteError(ctx, err)
	}
	if generation <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "missing required flag --generation (must be > 0)"})
	}
	return cli.WriteError(ctx, cli.NotImplemented("orchestrate admit"))
}
