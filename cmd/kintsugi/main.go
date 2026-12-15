// cmd/kintsugi is the orchestrator: the entry point of the repair loop.
//
// THE LOOP (the product):
//
//	run the suite -> cluster failures by (invariant, trace signature)
//	-> dispatch fix agents in parallel -> apply every candidate patch in
//	an isolated worktree -> score each on the FULL suite -> merge the
//	best, rejecting any patch that regresses a previously fixed seed
//	-> its failing seeds join the regression set forever -> next
//	generation.
//
// THE CONTRACT the loop enforces — the five invariants every trace must
// satisfy, judged by the checker (not yet built):
//
//	1. No lost acknowledged write
//	2. Monotonic reads
//	3. One leader per term
//	4. Log matching
//	5. Committed entries survive restart
//
// Plus the liveness floor that makes the stub store fail honestly:
// in any fault-free window, a Put must be acknowledged and a subsequent
// Get of the same key must return the last acknowledged value. Safety
// alone is passed vacuously by a store that does nothing; the floor is
// what turns absence of protocol into a failing grade.
//
// Agent write scope is store/ only, enforced by a diff path allowlist.
// The store starts as a stub floor; the protocol is expected to evolve
// out of the loop, generation by generation.
package main

import "fmt"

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

func main() {
	for gen := 1; ; gen++ {
		failures := runSuite()
		fmt.Printf("generation %d: %d failure(s)\n", gen, len(failures))

		if len(failures) == 0 {
			fmt.Println("nothing to repair: the suite is empty (testbed not built yet) or the store passes it")
			return
		}

		patches := dispatchAgents(failures)
		best, ok := selectBest(patches)
		if !ok {
			fmt.Println("no acceptable patch this generation")
			return
		}
		merge(best)
	}
}
