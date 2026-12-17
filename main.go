// kintsugi is the thin entry point for the kintsugi CLI.
//
// All command wiring lives under tools/root/cli and the role handler
// packages under tools/ so external modules cannot import the CLI.
package main

import (
	"os"

	_ "github.com/adarsh-kishore786/kintsugi/tools/attack"
	_ "github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
	_ "github.com/adarsh-kishore786/kintsugi/tools/root"
	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
	_ "github.com/adarsh-kishore786/kintsugi/tools/verify"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
