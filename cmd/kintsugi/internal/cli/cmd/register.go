package cmd

import "github.com/adarsh-kishore786/kintsugi/cmd/kintsugi/internal/cli"

func init() {
	cli.Register("generate", "seed -> schedule", cmdGenerate)
	cli.Register("run", "schedule -> trace + verdict", cmdRun)
	cli.Register("check", "trace -> verdict", cmdCheck)
	cli.Register("replay", "determinism health check", cmdReplay)
	cli.Register("validate", "proposal -> decision (dry-run door)", cmdValidate)
	cli.Register("admit", "proposal -> suite (the door)", cmdAdmit)
	cli.Register("bounds", "emit the limits", cmdBounds)
	cli.Register("feedback", "per-schedule feedback records", cmdFeedback)
	cli.Register("patch", "diff -> scored candidate", cmdPatch)
	cli.Register("loop", "generations: the product", cmdLoop)
	cli.Register("serve", "dashboard endpoint (read-only)", cmdServe)
	cli.Register("version", "code hash, contract/bounds versions", cmdVersion)
}
