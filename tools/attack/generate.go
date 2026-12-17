package attack

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

func cmdGenerate(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "attack generate")
	var opts cli.GenerateOptions
	var jsonOut bool
	fs.Int64Var(&opts.Seed, "seed", 0, "generator RNG seed")
	fs.IntVar(&opts.Count, "count", 0, "number of schedules to generate")
	fs.StringVar(&opts.Profile, "profile", "", "fault profile (crash-only|partition-heavy|delay-reorder|mixed)")
	fs.StringVar(&opts.Out, "out", "", "output suite (suites/train|suites/heldout)")
	fs.BoolVar(&opts.SeedSuite, "seed-suite", false, "explicitly allow seeding an existing suite")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if opts.Count <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "missing required flag --count (must be > 0)"})
	}
	if err := cli.RequireFlag("profile", opts.Profile); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("out", opts.Out); err != nil {
		return cli.WriteError(ctx, err)
	}
	if ctx.Deps.Generate == nil {
		return cli.WriteError(ctx, cli.NotImplemented("attack generate"))
	}
	result, err := ctx.Deps.Generate(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
