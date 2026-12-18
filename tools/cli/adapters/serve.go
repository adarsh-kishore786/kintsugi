package adapters

import (
	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
)

func Serve(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate serve")
	var port int
	var jsonOut bool
	fs.IntVar(&port, "port", 8080, "listen port")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if port <= 0 || port > 65535 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --port must be in 1..65535"})
	}
	if err := orchestrate.Serve(".", port, ctx.Stdout, jsonOut); err != nil {
		return cli.WriteError(ctx, err)
	}
	return 0
}
