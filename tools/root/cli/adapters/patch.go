package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func cmdPatch(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate patch")
	var diff, suite string
	var jsonOut bool
	fs.StringVar(&diff, "diff", "", "candidate diff file")
	fs.StringVar(&suite, "suite", "train", "suite to score against")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("diff", diff); err != nil {
		return cli.WriteError(ctx, err)
	}
	return cli.WriteError(ctx, cli.NotImplemented("orchestrate patch"))
}
