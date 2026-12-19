package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/cli"

// Commands returns the fixed CLI command tree.
func Commands() []cli.Command {
	return []cli.Command{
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
	}
}
