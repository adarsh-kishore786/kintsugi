package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func cmdValidate(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "attack validate")
	var proposal string
	var generation int
	var jsonOut bool
	fs.StringVar(&proposal, "proposal", "", "proposal file, directory, or stdin")
	fs.IntVar(&generation, "generation", 0, "optional generation for the quota check")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("proposal", proposal); err != nil {
		return cli.WriteError(ctx, err)
	}
	return cli.WriteError(ctx, cli.NotImplemented("attack validate"))
}
