// Command agents is the Kintsugi attack/heal harness (v2).
//
// One cycle:
//
//	phase 0  run the train suite against the current branch's store
//	phase 1  attack fan-out (hypothesis / mutation / swarm) -> validate
//	         -> run -> violating schedules admitted to the train suite
//	phase 2  ONE heal agent, bounded turns: all failures in one context,
//	         read-only deterministic tools + one patch per patch attempt,
//	         cascade feedback as the next turn
//	phase 3  accept iff zero regressions + strict improvement (partial
//	         fixes count); turn budget exhausted -> no branch
//	phase 4  commit the accepted patch on kintsugi/gen-NNN, branched
//	         from the previous cycle's branch
//
// Subcommand: `agents report` builds routing/growth insights from
// agents/results/*.jsonl.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/agents/tools"
)

type runConfig struct {
	root         string
	suiteDir     string
	resultsDir   string
	cycles       int
	attack       bool
	attackFanout int
	maxPatches   int
	maxToolCalls int
	maxTokens    int
	temperature  float64
	branchPrefix string
	baseBranch   string
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "report":
			if err := runReport(os.Args[2:]); err != nil {
				fatal(err)
			}
			return
		case "reset":
			if err := runReset(os.Args[2:]); err != nil {
				fatal(err)
			}
			return
		case "serve":
			if err := runServe(os.Args[2:]); err != nil {
				fatal(err)
			}
			return
		}
	}

	root := flag.String("root", ".", "repo root")
	suiteDir := flag.String("suite", "", "train suite dir (default <root>/agents/suite/train)")
	resultsDir := flag.String("results", "", "results dir (default <root>/agents/results)")
	cycles := flag.Int("cycles", 1, "number of generation cycles to run")
	attack := flag.Bool("attack", true, "run the attack fan-out each cycle")
	attackFanout := flag.Int("attack-fanout", 3, "attack attempts per cycle (parallel)")
	maxPatches := flag.Int("heal-patches", 8, "max patch proposals per heal cycle")
	maxToolCalls := flag.Int("heal-tools", 16, "max heal tool calls per cycle")
	maxTokens := flag.Int("max-tokens", 32768, "max completion tokens per call (auto-retried doubled once on finish_reason=length)")
	temperature := flag.Float64("temperature", -1, "sampling temperature (-1 omits it)")
	branchPrefix := flag.String("branch-prefix", "kintsugi/gen", "branch prefix for the evolution chain")
	baseBranch := flag.String("base-branch", "main", "base branch for generation 1")
	flag.Parse()

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fatal(err)
	}
	cfg := runConfig{
		root:         absRoot,
		suiteDir:     *suiteDir,
		resultsDir:   *resultsDir,
		cycles:       *cycles,
		attack:       *attack,
		attackFanout: *attackFanout,
		maxPatches:   *maxPatches,
		maxToolCalls: *maxToolCalls,
		maxTokens:    *maxTokens,
		temperature:  *temperature,
		branchPrefix: *branchPrefix,
		baseBranch:   *baseBranch,
	}
	if cfg.suiteDir == "" {
		cfg.suiteDir = filepath.Join(absRoot, "agents", "suite", "train")
	}
	if cfg.resultsDir == "" {
		cfg.resultsDir = filepath.Join(absRoot, "agents", "results")
	}
	if err := runCycles(cfg); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "kintsugi-agents:", err)
	os.Exit(1)
}

func runCycles(cfg runConfig) error {
	client, err := newNexusClient()
	if err != nil {
		return err
	}
	ctx := context.Background()
	tr := &tools.Placeholder{Root: cfg.root}
	nearMissDir := filepath.Join(filepath.Dir(cfg.suiteDir), "nearmiss")

	accepted := []acceptedNote{}
	failed := []failedNote{}
	attackSeq := 0

	fmt.Printf("== Kintsugi harness v2 ==\nroot: %s\nsuite: %s\n\n", cfg.root, cfg.suiteDir)

	for cycle := 1; cycle <= cfg.cycles; cycle++ {
		latest, latestGen, err := latestGenBranch(cfg.root, cfg.branchPrefix)
		if err != nil {
			return err
		}
		base := cfg.baseBranch
		gen := 1
		if latest != "" {
			base = latest
			gen = latestGen + 1
		}

		bi, err := createCycleWorktree(cfg.root, cfg.branchPrefix, base, gen)
		if err != nil {
			return err
		}
		fmt.Printf("\n=== cycle %d: branch %s (from %s) ===\n", gen, bi.Branch, base)
		fmt.Printf("-- phase 0: run suite on %s --\n", bi.storeDir())

		suitePaths, err := suiteFiles(cfg.suiteDir)
		if err != nil {
			_ = cleanupFailedCycle(bi)
			return err
		}
		if len(suitePaths) == 0 {
			_ = cleanupFailedCycle(bi)
			return fmt.Errorf("no schedules in %s", cfg.suiteDir)
		}

		// Phase 0: suite on the base branch's store.
		results, err := tr.RunSuite(bi.storeDir(), suitePaths)
		if err != nil {
			_ = cleanupFailedCycle(bi)
			return err
		}
		passedBefore := countPassed(results)
		total := len(results)
		fmt.Printf("[suite] base store: %d/%d pass\n", passedBefore, total)

		// Phase 1: attack fan-out.
		admittedCount := 0
		if cfg.attack && cfg.attackFanout > 0 {
			fmt.Printf("-- phase 1: attack fan-out (%d parallel attempts, modes hypothesis/mutation/swarm) --\n", cfg.attackFanout)
			suiteEntries, err := loadSuiteEntries(cfg.suiteDir)
			if err != nil {
				_ = cleanupFailedCycle(bi)
				return err
			}
			nearMissEntries, _ := loadSuiteEntries(nearMissDir)
			seqBase := attackSeq + 1
			attackSeq += cfg.attackFanout
			aout := runAttackFanout(ctx, attackConfig{
				Tools:           tr,
				Client:          client,
				ResultsDir:      cfg.resultsDir,
				SuiteDir:        cfg.suiteDir,
				NearMissDir:     nearMissDir,
				StoreDir:        bi.storeDir(),
				Branch:          bi.Branch,
				Cycle:           gen,
				Fanout:          cfg.attackFanout,
				MaxTokens:       cfg.maxTokens,
				Temperature:     cfg.temperature,
				SuiteEntries:    suiteEntries,
				NearMissEntries: nearMissEntries,
				Bounds:          tr.Bounds(),
				NextSeq:         seqBase,
			})
			for _, rec := range aout.Records {
				if err := appendAttempt(cfg.resultsDir, rec); err != nil {
					return err
				}
				fmt.Printf("[attack] %s\n", attackSummary(rec))
			}
			admittedCount = len(aout.Admitted)
			for i := range aout.Admitted {
				r := aout.Admitted[i]
				results = append(results, r)
				suitePaths = append(suitePaths, filepath.Join(cfg.suiteDir, r.Schedule))
			}
			sort.Strings(suitePaths)
			total = len(results)
			if admittedCount > 0 {
				fmt.Printf("[attack] %d new violating schedule(s) admitted to the train suite\n", admittedCount)
			}
		}

		failures := failingResults(results)
		if len(failures) == 0 {
			fmt.Printf("[cycle %d] suite passes (%d/%d); no heal needed — no new branch\n", gen, total, total)
			_ = cleanupFailedCycle(bi)
			_ = appendCycle(cfg.resultsDir, cycleRecord{
				Cycle: gen, Branch: bi.Branch, Base: base,
				PassedBefore: passedBefore, Total: total, Failures: 0,
				AttackAdmitted: admittedCount, HealAccepted: false, PassedAfter: total,
			})
			break
		}

		byInv := map[string]int{}
		for _, f := range failures {
			byInv[f.Invariant]++
		}
		fmt.Printf("[cycle %d] %d failure(s) to heal: %v\n", gen, len(failures), byInv)
		fmt.Printf("-- phase 2: ONE heal agent, all failures in one context (budget: %d patches, %d tool calls) --\n", cfg.maxPatches, cfg.maxToolCalls)

		// Phase 2 + 3: one bounded-turn heal agent; cascade per patch.
		healRes, err := runHeal(ctx, healConfig{
			Tools:        tr,
			Client:       client,
			ResultsDir:   cfg.resultsDir,
			SuiteDir:     cfg.suiteDir,
			SuitePaths:   suitePaths,
			StoreDir:     bi.storeDir(),
			Branch:       bi.Branch,
			Cycle:        gen,
			Failures:     failures,
			PrevPassing:  passingSet(results),
			PrevPassed:   countPassed(results),
			Total:        total,
			Accepted:     accepted,
			Failed:       failed,
			Bounds:       tr.Bounds(),
			MaxPatches:   cfg.maxPatches,
			MaxToolCalls: cfg.maxToolCalls,
			MaxTokens:    cfg.maxTokens,
			Temperature:  cfg.temperature,
		})
		if err != nil {
			_ = cleanupFailedCycle(bi)
			_ = appendCycle(cfg.resultsDir, cycleRecord{
				Cycle: gen, Branch: bi.Branch, Base: base,
				PassedBefore: passedBefore, Total: total, Failures: len(failures),
				AttackAdmitted: admittedCount, HealAccepted: false, PassedAfter: passedBefore,
				Detail: "error: " + err.Error(),
			})
			return err
		}
		failed = healRes.Failed

		if !healRes.Accepted {
			fmt.Printf("[heal] no acceptable patch after %d patch attempt(s), %d tool call(s) (last: %s: %s)\n",
				healRes.PatchAttempts, healRes.ToolCalls, healRes.LastRejection, truncate(healRes.LastDetail, 200))
			fmt.Printf("[cycle %d] no new branch — cleaning up %s\n", gen, bi.Branch)
			_ = cleanupFailedCycle(bi)
			_ = appendCycle(cfg.resultsDir, cycleRecord{
				Cycle: gen, Branch: bi.Branch, Base: base,
				PassedBefore: passedBefore, Total: total, Failures: len(failures),
				AttackAdmitted: admittedCount, HealAccepted: false, PassedAfter: passedBefore,
				PatchAttempts: healRes.PatchAttempts, ToolCalls: healRes.ToolCalls,
				Detail: healRes.LastRejection + ": " + healRes.LastDetail,
			})
			break
		}

		// Phase 4: apply accepted patch to the worktree and commit it.
		fmt.Printf("-- phase 4: commit accepted patch on %s --\n", bi.Branch)
		if _, err := healRes.Patch.ApplyToDir(bi.Worktree); err != nil {
			_ = cleanupFailedCycle(bi)
			return fmt.Errorf("apply accepted patch to worktree: %w", err)
		}
		commit, cerr := commitStore(bi, healRes.AcceptedNote.AttemptID, healRes.AcceptedNote.Invariant,
			healRes.Outcome.SuitePassed, healRes.Outcome.SuiteTotal)
		if cerr != nil {
			fmt.Printf("[heal] warning: git commit failed: %v\n", cerr)
		}
		accepted = append(accepted, *healRes.AcceptedNote)
		fmt.Printf("[heal] ACCEPTED %s patch=%s changed=%v\n",
			healRes.AcceptedNote.AttemptID, healRes.Patch.Hash(), healRes.Patch.ChangedFiles())
		fmt.Printf("[heal] suite %d/%d pass; committed %s on %s\n", healRes.Outcome.SuitePassed, healRes.Outcome.SuiteTotal, commit, bi.Branch)
		_ = appendCycle(cfg.resultsDir, cycleRecord{
			Cycle: gen, Branch: bi.Branch, Base: base,
			PassedBefore: passedBefore, Total: total, Failures: len(failures),
			AttackAdmitted: admittedCount, HealAccepted: true,
			PassedAfter:   healRes.Outcome.SuitePassed,
			PatchAttempts: healRes.PatchAttempts, ToolCalls: healRes.ToolCalls,
			DiffHash: healRes.Patch.Hash(), Commit: commit,
		})
	}

	if out, err := runGit(cfg.root, "for-each-ref", "--format=%(refname:short)", "refs/heads/"+cfg.branchPrefix+"-*"); err == nil && out != "" {
		fmt.Printf("\n[final] evolution branches: %s\n", strings.Join(strings.Fields(out), ", "))
	}
	fmt.Printf("[final] attempts: %s\n[final] cycles:   %s\n", filepath.Join(cfg.resultsDir, "attempts.jsonl"), filepath.Join(cfg.resultsDir, "cycles.jsonl"))
	return nil
}

func suiteFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !hasSuffix(e.Name(), ".json") {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Strings(out)
	return out, nil
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func loadSuiteEntries(dir string) ([]suiteEntry, error) {
	paths, err := suiteFiles(dir)
	if err != nil {
		return nil, err
	}
	var out []suiteEntry
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		out = append(out, suiteEntry{Name: filepath.Base(p), Raw: trimSpace(string(raw))})
	}
	return out, nil
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\t' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n' || s[len(s)-1] == '\t' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func failingResults(results []tools.ScheduleResult) []tools.ScheduleResult {
	var out []tools.ScheduleResult
	for _, r := range results {
		if !r.Pass {
			out = append(out, r)
		}
	}
	return out
}

func countPassed(results []tools.ScheduleResult) int {
	n := 0
	for _, r := range results {
		if r.Pass {
			n++
		}
	}
	return n
}

func passingSet(results []tools.ScheduleResult) map[string]bool {
	out := map[string]bool{}
	for _, r := range results {
		out[r.Schedule] = r.Pass
	}
	return out
}
