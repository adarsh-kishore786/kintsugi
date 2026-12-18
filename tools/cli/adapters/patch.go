package adapters

import (
	"fmt"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
)

func Patch(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate patch")
	var diff, suite string
	var jsonOut bool
	fs.StringVar(&diff, "diff", "", "candidate diff file")
	fs.StringVar(&suite, "suite", "train", "suite to score against")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("diff", diff); err != nil {
		return cli.WriteError(ctx, err)
	}

	res, err := orchestrate.EvaluatePatch(orchestrate.PatchOptions{
		Root:     ".",
		DiffPath: diff,
		Suite:    suite,
	})
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if jsonOut {
		if err := cli.WriteJSON(ctx, res); err != nil {
			return cli.WriteError(ctx, err)
		}
		return patchExitCode(res)
	}

	if res.RejectionReason != "" {
		fmt.Fprintf(ctx.Stdout, "REJECTED %s: %s\n", res.RejectionReason, res.Detail)
	}
	fmt.Fprintf(ctx.Stdout, "suite %s: %d/%d passed (baseline %d)\n", res.Suite, res.Passed, res.Total, res.BaselinePassed)
	if len(res.Regressions) > 0 {
		fmt.Fprintf(ctx.Stdout, "regressions: %s\n", strings.Join(res.Regressions, ","))
	}
	if len(res.Improved) > 0 {
		fmt.Fprintf(ctx.Stdout, "improved: %s\n", strings.Join(res.Improved, ","))
	}
	return patchExitCode(res)
}

func patchExitCode(res orchestrate.PatchResult) int {
	if res.OK() {
		return 0
	}
	return 1
}
