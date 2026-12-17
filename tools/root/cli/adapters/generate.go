package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"

func Generate(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "attack generate")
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
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if count <= 0 {
		return core.WriteError(ctx, &core.ExitError{Code: 2, Msg: "missing required flag --count (must be > 0)"})
	}
	if err := core.RequireFlag("profile", profile); err != nil {
		return core.WriteError(ctx, err)
	}
	if err := core.RequireFlag("out", out); err != nil {
		return core.WriteError(ctx, err)
	}
	return core.WriteError(ctx, core.NotImplemented("attack generate"))
}
