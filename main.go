// kintsugi is the thin entry point for the kintsugi CLI.
//
// All command wiring lives under tools/root/cli and its adapters.
package main

import (
	"os"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
	_ "github.com/adarsh-kishore786/kintsugi/tools/root/cli/adapters"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
