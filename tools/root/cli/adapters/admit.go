package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"

func Admit(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "orchestrate admit")
	var proposals string
	var generation int
	var jsonOut bool
	fs.StringVar(&proposals, "proposals", "", "proposals directory")
	fs.IntVar(&generation, "generation", 0, "generation number")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if err := core.RequireFlag("proposals", proposals); err != nil {
		return core.WriteError(ctx, err)
	}
	if generation <= 0 {
		return core.WriteError(ctx, &core.ExitError{Code: 2, Msg: "missing required flag --generation (must be > 0)"})
	}
	return core.WriteError(ctx, core.NotImplemented("orchestrate admit"))
}
