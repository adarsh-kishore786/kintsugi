package verify

import "github.com/adarsh-kishore786/kintsugi/tools/root/cli"

func init() {
	cli.RegisterGroup("verify", "schedule and trace verification (heal agents)",
		cli.Subcommand{Name: "run", Summary: "schedule -> trace + verdict", Run: cmdRun},
		cli.Subcommand{Name: "replay", Summary: "determinism health check", Run: cmdReplay},
		cli.Subcommand{Name: "check", Summary: "trace -> verdict", Run: cmdCheck},
	)
}
