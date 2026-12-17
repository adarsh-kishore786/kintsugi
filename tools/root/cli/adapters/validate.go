package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"

func Validate(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "attack validate")
	var proposal string
	var generation int
	var jsonOut bool
	fs.StringVar(&proposal, "proposal", "", "proposal file, directory, or stdin")
	fs.IntVar(&generation, "generation", 0, "optional generation for the quota check")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if err := core.RequireFlag("proposal", proposal); err != nil {
		return core.WriteError(ctx, err)
	}
	return core.WriteError(ctx, core.NotImplemented("attack validate"))
}
