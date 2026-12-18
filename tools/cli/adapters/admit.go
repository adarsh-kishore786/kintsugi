package adapters

import (
	"fmt"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
)

func Admit(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate admit")
	var proposals string
	var generation int
	var jsonOut bool
	fs.StringVar(&proposals, "proposals", "", "proposals directory")
	fs.IntVar(&generation, "generation", 0, "generation number")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("proposals", proposals); err != nil {
		return cli.WriteError(ctx, err)
	}
	if generation <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "missing required flag --generation (must be > 0)"})
	}

	res, err := orchestrate.Admit(orchestrate.AdmitOptions{
		Root:       ".",
		Proposals:  proposals,
		Generation: generation,
	})
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if jsonOut {
		if err := cli.WriteJSON(ctx, res); err != nil {
			return cli.WriteError(ctx, err)
		}
	} else {
		for _, rec := range res.Records {
			switch rec.Status {
			case "admitted":
				fmt.Fprintf(ctx.Stdout, "%s: ADMITTED %s\n", rec.Proposal, rec.Hash)
			case "duplicate":
				fmt.Fprintf(ctx.Stdout, "%s: DUPLICATE %s\n", rec.Proposal, rec.Hash)
			default:
				fmt.Fprintf(ctx.Stdout, "%s: REJECTED codes=%s\n", rec.Proposal, strings.Join(rec.Codes, ","))
			}
		}
	}
	if len(res.Admitted) == 0 && res.RejectedOutright() {
		return 1
	}
	return 0
}
