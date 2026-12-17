package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"

func Check(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "verify check")
	var trace string
	var jsonOut bool
	fs.StringVar(&trace, "trace", "", "trace file")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if err := core.RequireFlag("trace", trace); err != nil {
		return core.WriteError(ctx, err)
	}
	return core.WriteError(ctx, core.NotImplemented("verify check"))
}
