package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"

func Run(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "verify run")
	var schedule, store string
	var failOnViolation, jsonOut bool
	fs.StringVar(&schedule, "schedule", "", "schedule file or id")
	fs.StringVar(&store, "store", "", "store directory")
	fs.BoolVar(&failOnViolation, "fail-on-violation", false, "exit 1 when the verdict fails")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if err := core.RequireFlag("schedule", schedule); err != nil {
		return core.WriteError(ctx, err)
	}
	return core.WriteError(ctx, core.NotImplemented("verify run"))
}
