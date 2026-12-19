// Command agents is the Kintsugi attack/heal harness (v3, built on
// Google ADK Go v2).
//
// One cycle is an ADK workflow graph (cycle.go):
//
//	suite -> attack fan-out -> heal agent -> route -> commit | cleanup
//
// The heal agent is an ADK LlmAgent with typed function tools and a
// framework-managed tool loop; attack agents are ADK LlmAgents run in
// parallel. The model is a custom ADK model.LLM over Fireworks Nexus
// (model "auto") with retries and full telemetry.
//
// Subcommands: report, metrics, reset, serve, scale, suite.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/agents/tools"
)

type runConfig struct {
	root          string
	suiteDir      string
	resultsDir    string
	cycles        int
	attack        bool
	attackFanout  int
	maxPatches    int
	maxToolCalls  int
	maxTokens     int
	temperature   float64
	branchPrefix  string
	baseBranch    string
	spendCap      float64
	plateau       int
	maxErrors     int
	refactorEvery int
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "report":
			if err := runReport(os.Args[2:]); err != nil {
				fatal(err)
			}
			return
		case "metrics":
			if err := runMetrics(os.Args[2:]); err != nil {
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
		case "scale":
			if err := runScale(os.Args[2:]); err != nil {
				fatal(err)
			}
			return
		case "suite":
			if err := runSuiteGen(os.Args[2:]); err != nil {
				fatal(err)
			}
			return
		}
	}

	root := flag.String("root", ".", "repo root")
	suiteDir := flag.String("suite", "", "train suite dir (default <root>/suites/train)")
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
	spendCap := flag.Float64("spend-cap", 5, "stop when this run spends this many USD (0 = no cap)")
	plateau := flag.Int("plateau", 5, "stop after N consecutive cycles with no accepted patch and no admitted attack (0 = off)")
	maxErrors := flag.Int("max-errors", 3, "stop after N consecutive model errors (0 = off)")
	refactorEvery := flag.Int("refactor-every", 5, "every Nth cycle with a green suite runs a quality-only refactor generation (0 = off)")
	flag.Parse()

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fatal(err)
	}
	cfg := runConfig{
		root:          absRoot,
		suiteDir:      *suiteDir,
		resultsDir:    *resultsDir,
		cycles:        *cycles,
		attack:        *attack,
		attackFanout:  *attackFanout,
		maxPatches:    *maxPatches,
		maxToolCalls:  *maxToolCalls,
		maxTokens:     *maxTokens,
		temperature:   *temperature,
		branchPrefix:  *branchPrefix,
		baseBranch:    *baseBranch,
		spendCap:      *spendCap,
		plateau:       *plateau,
		maxErrors:     *maxErrors,
		refactorEvery: *refactorEvery,
	}
	if cfg.suiteDir == "" {
		cfg.suiteDir = filepath.Join(absRoot, "suites", "train")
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
	tr := &tools.InfraTools{Root: cfg.root}

	rs := &cycleRunState{}

	fmt.Printf("== Kintsugi harness v3 (Google ADK Go v2) ==\nroot: %s\nsuite: %s\n", cfg.root, cfg.suiteDir)
	costStart := resultsCost(cfg.resultsDir)
	plateauCount, errorCount := 0, 0
	stopReason := ""
	startAttempt := countCycles(cfg.resultsDir) + 1
	for cycle := 1; cycle <= cfg.cycles; cycle++ {
		attempt := startAttempt + cycle - 1
		st, _, _, err := runOneCycle(ctx, cfg, client, tr, rs, attempt)
		if err != nil {
			return err
		}
		if st.Heal.LastRejection == "error" {
			errorCount++
		} else {
			errorCount = 0
		}
		if st.Heal.Accepted {
			plateauCount = 0
		} else if st.AttackAdmitted == 0 {
			plateauCount++
		} else {
			plateauCount = 0
		}
		spent := resultsCost(cfg.resultsDir) - costStart
		if cfg.spendCap > 0 && spent >= cfg.spendCap {
			stopReason = fmt.Sprintf("spend cap reached ($%.3f >= $%.3f)", spent, cfg.spendCap)
		} else if cfg.plateau > 0 && plateauCount >= cfg.plateau {
			stopReason = fmt.Sprintf("plateau: %d cycles without accepted patch or admitted attack", plateauCount)
		} else if cfg.maxErrors > 0 && errorCount >= cfg.maxErrors {
			stopReason = fmt.Sprintf("error streak: %d consecutive model errors", errorCount)
		}
		if stopReason != "" {
			break
		}
	}
	if stopReason != "" {
		fmt.Printf("\n[stop] %s\n", stopReason)
	}

	if out, err := runGit(cfg.root, "for-each-ref", "--format=%(refname:short)", "refs/heads/"+cfg.branchPrefix+"-*"); err == nil && out != "" {
		fmt.Printf("\n[final] evolution branches: %s\n", strings.Join(strings.Fields(out), ", "))
	}
	fmt.Printf("[final] attempts: %s\n[final] cycles:   %s\n", filepath.Join(cfg.resultsDir, "attempts.jsonl"), filepath.Join(cfg.resultsDir, "cycles.jsonl"))
	return nil
}

// cycleRunState carries cross-cycle history through the harness.
type cycleRunState struct {
	Accepted       []acceptedNote
	Failed         []failedNote
	AttackSeq      int
	AttackHistory  []string
	NoAcceptStreak int
	OverrideBase   string
}

// runOneCycle prepares the next generation branch/worktree and runs one
// ADK cycle workflow.
func runOneCycle(ctx context.Context, cfg runConfig, client *nexusClient, tr *tools.InfraTools, rs *cycleRunState, attempt int) (*cycleState, int, branchInfo, error) {
	latest, latestGen, err := latestGenBranch(cfg.root, cfg.branchPrefix)
	if err != nil {
		return nil, 0, branchInfo{}, err
	}
	base := cfg.baseBranch
	gen := 1
	if latest != "" {
		base = latest
		gen = latestGen + 1
	}
	if rs.OverrideBase != "" {
		base = rs.OverrideBase
		rs.OverrideBase = ""
		fmt.Printf("[archive] stagnation branch: starting gen %d from archived ancestor %s\n", gen, truncate(base, 12))
	}
	bi, err := createCycleWorktree(cfg.root, cfg.branchPrefix, base, gen)
	if err != nil {
		return nil, gen, branchInfo{}, err
	}
	refactorDue := cfg.refactorEvery > 0 && attempt%cfg.refactorEvery == 0
	st, err := runCycleWorkflow(ctx, cfg, client, tr, bi, gen, rs.Accepted, rs.Failed, rs.AttackSeq, rs.AttackHistory, rs.NoAcceptStreak >= 2, refactorDue)
	if err != nil {
		_ = cleanupFailedCycle(bi)
		return nil, gen, bi, err
	}
	rs.Accepted = st.Accepted
	rs.Failed = st.Failed
	rs.AttackSeq = st.AttackSeq
	rs.AttackHistory = st.AttackHistory
	if st.Heal.Accepted {
		rs.NoAcceptStreak = 0
	} else if st.Heal.RefactorAttempt {
		// A failed refactor generation is opportunistic, not stagnation.
	} else {
		rs.NoAcceptStreak++
		if rs.NoAcceptStreak >= 2 {
			if best, ok := bestAncestor(cfg.resultsDir); ok {
				rs.OverrideBase = best.FullCommit
				fmt.Printf("[archive] no accepted patch for %d cycles; next cycle will branch from best ancestor gen %d\n", rs.NoAcceptStreak, best.Generation)
			}
		}
	}
	return st, gen, bi, nil
}

// resultsCost sums costUsd from the attempts log.
func resultsCost(resultsDir string) float64 {
	var total float64
	_ = readJSONLines(filepath.Join(resultsDir, "attempts.jsonl"), func(line []byte) error {
		var rec attemptRecord
		if json.Unmarshal(line, &rec) == nil {
			total += rec.CostUSD
		}
		return nil
	})
	return total
}

func suiteFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Strings(out)
	return out, nil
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
		out = append(out, suiteEntry{Name: filepath.Base(p), Raw: strings.TrimSpace(string(raw))})
	}
	return out, nil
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
		if r.Pass {
			out[r.Schedule] = true
		}
	}
	return out
}

// runSuiteGen writes the seeded anchor train suite and the sealed
// held-out family (different seed lineage) with the deterministic
// generator. Zero LLM calls.
func runSuiteGen(args []string) error {
	fs := flag.NewFlagSet("suite", flag.ExitOnError)
	root := fs.String("root", ".", "repo root")
	count := fs.Int("count", 60, "anchor train schedules")
	heldoutCount := fs.Int("heldout-count", 30, "heldout schedules")
	seedBase := fs.Int64("seed-base", 2000, "base seed for train; heldout adds 1000000")
	out := fs.String("out", "", "train suite dir (default <root>/suites/train)")
	heldoutOut := fs.String("heldout-out", "", "heldout suite dir (default <root>/suites/heldout)")
	_ = fs.Parse(args)
	absRoot, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if *out == "" {
		*out = filepath.Join(absRoot, "suites", "train")
	}
	if *heldoutOut == "" {
		*heldoutOut = filepath.Join(absRoot, "suites", "heldout")
	}
	if err := generateSuite(*out, *count, *seedBase, false); err != nil {
		return err
	}
	if err := generateSuite(*heldoutOut, *heldoutCount, *seedBase, true); err != nil {
		return err
	}
	fmt.Printf("suite: wrote %d anchor schedules to %s\n", *count, *out)
	fmt.Printf("suite: wrote %d heldout schedules to %s (sealed; never enters prompts)\n", *heldoutCount, *heldoutOut)
	return nil
}

// countCycles returns the number of cycle records already logged.
func countCycles(resultsDir string) int {
	n := 0
	_ = readJSONLines(filepath.Join(resultsDir, "cycles.jsonl"), func([]byte) error {
		n++
		return nil
	})
	return n
}
