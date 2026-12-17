package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func cmdRun(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "verify run")
	var schedule, store string
	var failOnViolation, jsonOut bool
	fs.StringVar(&schedule, "schedule", "", "schedule file or id")
	fs.StringVar(&store, "store", "", "store directory")
	fs.BoolVar(&failOnViolation, "fail-on-violation", false, "exit 1 when the verdict fails")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("schedule", schedule); err != nil {
		return cli.WriteError(ctx, err)
	}
	return cli.WriteError(ctx, cli.NotImplemented("verify run"))
}
