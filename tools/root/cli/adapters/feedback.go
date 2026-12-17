package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"

func Feedback(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "orchestrate feedback")
	var generation int
	var schedule string
	var jsonOut bool
	fs.IntVar(&generation, "generation", 0, "generation number")
	fs.StringVar(&schedule, "schedule", "", "schedule id")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if generation <= 0 {
		return core.WriteError(ctx, &core.ExitError{Code: 2, Msg: "missing required flag --generation (must be > 0)"})
	}
	return core.WriteError(ctx, core.NotImplemented("orchestrate feedback"))
}
