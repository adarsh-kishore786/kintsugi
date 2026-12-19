// kintsugi is the entry point for the agent-loop infrastructure.
//
// Run `go run . --agents 3 --loops 2` to start the attack/heal loop.
// The agent-facing `kintsugi` CLI tool lives in cmd/kintsugi.
package main

import (
	"fmt"
	"os"

	"github.com/adarsh-kishore786/kintsugi/agents/infra"
)

func main() {
	if err := infra.Main(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "kintsugi:", err)
		os.Exit(1)
	}
}
