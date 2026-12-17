package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func cmdCheck(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "verify check")
	var trace string
	var jsonOut bool
	fs.StringVar(&trace, "trace", "", "trace file")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("trace", trace); err != nil {
		return cli.WriteError(ctx, err)
	}
	return cli.WriteError(ctx, cli.NotImplemented("verify check"))
}
