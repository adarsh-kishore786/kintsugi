package orchestrate

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

func cmdFeedback(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate feedback")
	var opts cli.FeedbackOptions
	var jsonOut bool
	fs.IntVar(&opts.Generation, "generation", 0, "generation number")
	fs.StringVar(&opts.Schedule, "schedule", "", "schedule id")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if opts.Generation <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "missing required flag --generation (must be > 0)"})
	}
	if ctx.Deps.Feedback == nil {
		return cli.WriteError(ctx, cli.NotImplemented("orchestrate feedback"))
	}
	result, err := ctx.Deps.Feedback(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
