package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"

func Patch(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "orchestrate patch")
	var diff, suite string
	var jsonOut bool
	fs.StringVar(&diff, "diff", "", "candidate diff file")
	fs.StringVar(&suite, "suite", "train", "suite to score against")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if err := core.RequireFlag("diff", diff); err != nil {
		return core.WriteError(ctx, err)
	}
	return core.WriteError(ctx, core.NotImplemented("orchestrate patch"))
}
