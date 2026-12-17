package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

// Commands returns the fixed CLI command tree.
func Commands() []cli.Command {
	return []cli.Command{
		{Name: "bounds", Summary: "emit the limits", Run: Bounds},
		{
			Name: "attack", Summary: "schedule authoring (attack agents)",
			Children: []cli.Command{
				{Name: "generate", Summary: "seed -> schedule", Run: Generate},
				{Name: "validate", Summary: "proposal -> decision (dry-run door)", Run: Validate},
			},
		},
		{
			Name: "verify", Summary: "schedule and trace verification (heal agents)",
			Children: []cli.Command{
				{Name: "run", Summary: "schedule -> trace + verdict", Run: Run},
				{Name: "replay", Summary: "determinism health check", Run: Replay},
				{Name: "check", Summary: "trace -> verdict", Run: Check},
			},
		},
		{
			Name: "orchestrate", Summary: "harness/orchestrator operations",
			Children: []cli.Command{
				{Name: "admit", Summary: "proposal -> suite (the door)", Run: Admit},
				{Name: "feedback", Summary: "per-schedule feedback records", Run: Feedback},
				{Name: "patch", Summary: "diff -> scored candidate", Run: Patch},
				{Name: "loop", Summary: "generations: the product", Run: Loop},
				{Name: "serve", Summary: "dashboard endpoint (read-only)", Run: Serve},
			},
		},
	}
}
