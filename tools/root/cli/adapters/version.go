package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func cmdVersion(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "version")
	var jsonOut bool
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	return cli.WriteError(ctx, cli.NotImplemented("version"))
}
