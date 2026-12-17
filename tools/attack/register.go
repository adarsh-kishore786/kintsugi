package attack

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func init() {
	cli.RegisterGroup("attack", "schedule authoring (attack agents)",
		cli.Subcommand{Name: "generate", Summary: "seed -> schedule", Run: cmdGenerate},
		cli.Subcommand{Name: "validate", Summary: "proposal -> decision (dry-run door)", Run: cmdValidate},
	)
}
