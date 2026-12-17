package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func cmdReplay(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "verify replay")
	var schedule, against string
	var times int
	var jsonOut bool
	fs.StringVar(&schedule, "schedule", "", "schedule file")
	fs.IntVar(&times, "times", 100, "number of in-process replays")
	fs.StringVar(&against, "against", "", "stored trace to compare against")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("schedule", schedule); err != nil {
		return cli.WriteError(ctx, err)
	}
	if times <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --times must be > 0"})
	}
	return cli.WriteError(ctx, cli.NotImplemented("verify replay"))
}
