// cmd/kintsugi is the thin entry point for the kintsugi CLI.
//
// All command wiring lives under cmd/kintsugi/commands and
// cmd/kintsugi/internal/cli so external modules cannot import it. The
// command surface is specified in research/spec-cli.md.
package main

import (
	"os"

	// Blank import registers all subcommands with internal/cli via init().
	"github.com/adarsh-kishore786/kintsugi/cmd/kintsugi/internal/cli"
	_ "github.com/adarsh-kishore786/kintsugi/cmd/kintsugi/internal/cli/cmd"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
