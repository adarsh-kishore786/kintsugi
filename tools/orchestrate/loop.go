package orchestrate

import (
	"context"
	"fmt"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli"
)

// Failure is one invariant violation found by the checker, clustered by
// (invariant, trace signature) so one cluster is one bug class.
type Failure struct {
	Invariant string
	Detail    string
}

// Patch is one candidate repair proposed by a fix agent: a unified diff
// against store/, plus the model that served the attempt (Nexus
// routing telemetry).
type Patch struct {
	Diff  string
	Model string
}

// The loop's stages, in shape only. Each returns nothing until the
// deterministic testbed (simulator + checker + suites) exists.

// runSuite executes every schedule against the current store and
// returns the failures. TODO: deterministic testbed.
func runSuite() []Failure { return nil }

// dispatchAgents fans out fix agents for each failure cluster, one call
// per patch attempt. TODO: Nexus integration.
func dispatchAgents(failures []Failure) []Patch { return nil }

// selectBest scores every candidate on the full suite, applies the
// regression gate, and returns the winner. TODO: patch runner.
func selectBest(patches []Patch) (Patch, bool) { return Patch{}, false }

// merge applies the winning patch to store/ and records the generation.
// TODO: results store.
func merge(p Patch) bool { return false }

// loopStub is the preserved skeleton of the future loop command. It is
// replaced by the real orchestrator once the testbed and harness exist.
func loopStub(ctx *cli.Context) int {
	for gen := 1; ; gen++ {
		failures := runSuite()
		fmt.Fprintf(ctx.Stdout, "generation %d: %d failure(s)\n", gen, len(failures))

		if len(failures) == 0 {
			fmt.Fprintln(ctx.Stdout, "nothing to repair: the suite is empty (testbed not built yet) or the store passes it")
			return 0
		}

		patches := dispatchAgents(failures)
		best, ok := selectBest(patches)
		if !ok {
			fmt.Fprintln(ctx.Stdout, "no acceptable patch this generation")
			return 0
		}
		merge(best)
	}
}

func cmdLoop(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "orchestrate loop")
	var opts cli.LoopOptions
	var jsonOut bool
	fs.IntVar(&opts.HealConcurrency, "heal-concurrency", 1, "heal fan-out concurrency")
	fs.StringVar(&opts.Budget, "budget", "", "budget")
	fs.StringVar(&opts.Admission, "admission", "live", "admission mode (frozen|bank|live)")
	fs.Float64Var(&opts.AttackRate, "attack-rate", 0, "attack proposal rate")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if opts.HealConcurrency <= 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --heal-concurrency must be > 0"})
	}
	switch opts.Admission {
	case "frozen", "bank", "live":
	default:
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --admission must be frozen|bank|live"})
	}
	if ctx.Deps.Loop == nil {
		return loopStub(ctx)
	}
	result, err := ctx.Deps.Loop(context.Background(), opts)
	return cli.Finish(ctx, jsonOut, result, err)
}
