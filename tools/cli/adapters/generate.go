package adapters

import (
	"flag"
	"fmt"

	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/cli"
)

func Generate(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "attack generate")
	var seed int64
	var count int
	var profile, out string
	var seedSuite, jsonOut bool
	fs.Int64Var(&seed, "seed", 0, "generator RNG seed")
	fs.IntVar(&count, "count", 0, "number of schedules to generate")
	fs.StringVar(&profile, "profile", "", "fault profile (crash-only|partition-heavy|delay-reorder|mixed)")
	fs.StringVar(&out, "out", "", "output suite (suites/train|suites/heldout)")
	fs.BoolVar(&seedSuite, "seed-suite", false, "explicitly allow seeding an existing suite")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	seedSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "seed" {
			seedSet = true
		}
	})
	if !seedSet {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "missing required flag --seed"})
	}
	if count <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "missing required flag --count (must be > 0)"})
	}
	if err := cli.RequireFlag("profile", profile); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("out", out); err != nil {
		return cli.WriteError(ctx, err)
	}

	res, err := attack.Generate(attack.GenerateOptions{
		Seed:      seed,
		Count:     count,
		Profile:   profile,
		Out:       out,
		SeedSuite: seedSuite,
	})
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if jsonOut {
		if err := cli.WriteJSON(ctx, res); err != nil {
			return cli.WriteError(ctx, err)
		}
		return 0
	}
	if res.SeededExisting {
		fmt.Fprintf(ctx.Stderr, "kintsugi attack generate: seeding existing suite %s (--seed-suite)\n", res.Out)
	}
	for _, g := range res.Generated {
		fmt.Fprintf(ctx.Stdout, "%s\n", g.Hash)
	}
	return 0
}
