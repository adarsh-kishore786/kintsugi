package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"

func Serve(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "orchestrate serve")
	var port int
	var jsonOut bool
	fs.IntVar(&port, "port", 8080, "listen port")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if port <= 0 || port > 65535 {
		return core.WriteError(ctx, &core.ExitError{Code: 2, Msg: "flag --port must be in 1..65535"})
	}
	return core.WriteError(ctx, core.NotImplemented("orchestrate serve"))
}
