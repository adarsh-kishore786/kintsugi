package orchestrate

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func init() {
	cli.RegisterGroup("orchestrate", "harness/orchestrator operations",
		cli.Subcommand{Name: "admit", Summary: "proposal -> suite (the door)", Run: cmdAdmit},
		cli.Subcommand{Name: "feedback", Summary: "per-schedule feedback records", Run: cmdFeedback},
		cli.Subcommand{Name: "patch", Summary: "diff -> scored candidate", Run: cmdPatch},
		cli.Subcommand{Name: "loop", Summary: "generations: the product", Run: cmdLoop},
		cli.Subcommand{Name: "serve", Summary: "dashboard endpoint (read-only)", Run: cmdServe},
	)
}
