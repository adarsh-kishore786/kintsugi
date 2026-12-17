// kintsugi is the thin entry point for the kintsugi CLI.
//
// Command wiring lives in tools/root/cli/adapters.
package main

import (
	"os"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/root/cli/adapters"
)

func main() {
	ctx := &cli.Context{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(cli.Run(ctx, adapters.Commands(), os.Args[1:]))
}
