package adapters

import (
	"fmt"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
)

func Feedback(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate feedback")
	var generation int
	var schedule string
	var jsonOut bool
	fs.IntVar(&generation, "generation", 0, "generation number")
	fs.StringVar(&schedule, "schedule", "", "schedule id")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if generation <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "missing required flag --generation (must be > 0)"})
	}

	records, err := orchestrate.Feedback(orchestrate.FeedbackOptions{
		Root:       ".",
		Generation: generation,
		Schedule:   schedule,
	})
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if jsonOut {
		if err := cli.WriteJSON(ctx, records); err != nil {
			return cli.WriteError(ctx, err)
		}
		return 0
	}
	for _, rec := range records {
		if rec.Pass {
			fmt.Fprintf(ctx.Stdout, "%s: PASS atoms=%d new=%d\n", rec.Schedule, rec.AtomCount, len(rec.NewAtoms))
		} else {
			fmt.Fprintf(ctx.Stdout, "%s: FAIL invariant=%s trace_line=%d atoms=%d new=%d\n",
				rec.Schedule, rec.Invariant, rec.TraceLine, rec.AtomCount, len(rec.NewAtoms))
			if rec.Detail != "" {
				fmt.Fprintf(ctx.Stdout, "  %s\n", rec.Detail)
			}
		}
		if len(rec.NewAtoms) > 0 {
			fmt.Fprintf(ctx.Stdout, "  new_atoms=%s\n", strings.Join(rec.NewAtoms, ","))
		}
	}
	return 0
}
