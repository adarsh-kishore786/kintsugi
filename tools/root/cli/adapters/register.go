package adapters

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func init() {
	cli.Register("bounds", "emit the limits", cmdBounds)
	cli.Register("version", "code hash, contract/bounds versions", cmdVersion)

	cli.RegisterGroup("attack", "schedule authoring (attack agents)",
		cli.Subcommand{Name: "generate", Summary: "seed -> schedule", Run: cmdGenerate},
		cli.Subcommand{Name: "validate", Summary: "proposal -> decision (dry-run door)", Run: cmdValidate},
	)

	cli.RegisterGroup("verify", "schedule and trace verification (heal agents)",
		cli.Subcommand{Name: "run", Summary: "schedule -> trace + verdict", Run: cmdRun},
		cli.Subcommand{Name: "replay", Summary: "determinism health check", Run: cmdReplay},
		cli.Subcommand{Name: "check", Summary: "trace -> verdict", Run: cmdCheck},
	)

	cli.RegisterGroup("orchestrate", "harness/orchestrator operations",
		cli.Subcommand{Name: "admit", Summary: "proposal -> suite (the door)", Run: cmdAdmit},
		cli.Subcommand{Name: "feedback", Summary: "per-schedule feedback records", Run: cmdFeedback},
		cli.Subcommand{Name: "patch", Summary: "diff -> scored candidate", Run: cmdPatch},
		cli.Subcommand{Name: "loop", Summary: "generations: the product", Run: cmdLoop},
		cli.Subcommand{Name: "serve", Summary: "dashboard endpoint (read-only)", Run: cmdServe},
	)
}
