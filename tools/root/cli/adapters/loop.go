package adapters

import (
	"fmt"

	"github.com/adarsh-kishore786/kintsugi/tools/root/cli/core"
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
type patchCandidate struct {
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
func dispatchAgents(failures []Failure) []patchCandidate { return nil }

// selectBest scores every candidate on the full suite, applies the
// regression gate, and returns the winner. TODO: patch runner.
func selectBest(patches []patchCandidate) (patchCandidate, bool) { return patchCandidate{}, false }

// merge applies the winning patch to store/ and records the generation.
// TODO: results store.
func merge(p patchCandidate) bool { return false }

// loopStub is the preserved skeleton of the future loop command. It is
// replaced by the real orchestrator once the testbed and harness exist.
func loopStub(ctx *core.Context) int {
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

func Loop(ctx *core.Context, args []string) int {
	fs := core.NewFlagSet(ctx, "orchestrate loop")
	var healConcurrency int
	var budget, admission string
	var attackRate float64
	var jsonOut bool
	fs.IntVar(&healConcurrency, "heal-concurrency", 1, "heal fan-out concurrency")
	fs.StringVar(&budget, "budget", "", "budget")
	fs.StringVar(&admission, "admission", "live", "admission mode (frozen|bank|live)")
	fs.Float64Var(&attackRate, "attack-rate", 0, "attack proposal rate")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := core.ParseFlags(ctx, fs, args); err != nil {
		return core.WriteError(ctx, err)
	}
	if healConcurrency <= 0 {
		return core.WriteError(ctx, &core.ExitError{Code: 2, Msg: "flag --heal-concurrency must be > 0"})
	}
	switch admission {
	case "frozen", "bank", "live":
	default:
		return core.WriteError(ctx, &core.ExitError{Code: 2, Msg: "flag --admission must be frozen|bank|live"})
	}
	return loopStub(ctx)
}
