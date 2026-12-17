package orchestrate

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

func cmdServe(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate serve")
	var opts cli.ServeOptions
	var jsonOut bool
	fs.IntVar(&opts.Port, "port", 8080, "listen port")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if opts.Port <= 0 || opts.Port > 65535 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --port must be in 1..65535"})
	}
	if ctx.Deps.Serve == nil {
		return cli.WriteError(ctx, cli.NotImplemented("orchestrate serve"))
	}
	if err := ctx.Deps.Serve(context.Background(), opts); err != nil {
		return cli.WriteError(ctx, err)
	}
	return 0
}
