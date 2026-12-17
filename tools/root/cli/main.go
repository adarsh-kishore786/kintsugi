package cli

import (
	"io"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli/adapters"
	"github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"
)

var commands = []core.Command{
	{Name: "bounds", Summary: "emit the limits", Run: adapters.Bounds},
	{Name: "version", Summary: "code hash, contract/bounds versions", Run: adapters.Version},
	{
		Name: "attack", Summary: "schedule authoring (attack agents)",
		Children: []core.Command{
			{Name: "generate", Summary: "seed -> schedule", Run: adapters.Generate},
			{Name: "validate", Summary: "proposal -> decision (dry-run door)", Run: adapters.Validate},
		},
	},
	{
		Name: "verify", Summary: "schedule and trace verification (heal agents)",
		Children: []core.Command{
			{Name: "run", Summary: "schedule -> trace + verdict", Run: adapters.Run},
			{Name: "replay", Summary: "determinism health check", Run: adapters.Replay},
			{Name: "check", Summary: "trace -> verdict", Run: adapters.Check},
		},
	},
	{
		Name: "orchestrate", Summary: "harness/orchestrator operations",
		Children: []core.Command{
			{Name: "admit", Summary: "proposal -> suite (the door)", Run: adapters.Admit},
			{Name: "feedback", Summary: "per-schedule feedback records", Run: adapters.Feedback},
			{Name: "patch", Summary: "diff -> scored candidate", Run: adapters.Patch},
			{Name: "loop", Summary: "generations: the product", Run: adapters.Loop},
			{Name: "serve", Summary: "dashboard endpoint (read-only)", Run: adapters.Serve},
		},
	},
}

// Run dispatches args against the fixed command tree.
func Run(ctx *core.Context, args []string) int {
	return core.Run(ctx, commands, args)
}

// Main runs the CLI with the given streams.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx := &core.Context{Stdin: stdin, Stdout: stdout, Stderr: stderr}
	return Run(ctx, args)
}
