// Package infra implements the Kintsugi agent-loop infrastructure.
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
// The root main.go is the entry point; it calls Main. Subcommands:
// report, metrics, reset, serve, scale, suite.
package infra

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/tools"
)

type runConfig struct {
	root             string
	suiteDir         string
	resultsDir       string
	cycles           int
	attack           bool
	attackFanout     int
	maxPatches       int
	maxModelCalls    int
	attackModelCalls int
	maxTokens        int
	temperature      float64
	branchPrefix     string
	baseBranch       string
	spendCap         float64
	plateau          int
	maxErrors        int
	refactorEvery    int
}

// Main runs the agent-loop infrastructure with CLI args (excluding the
// program name). It accepts --agents and --loops as the primary knobs,
// plus the existing harness flags and subcommands.
func Main(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "report":
			return runReport(args[1:])
		case "metrics":
			return runMetrics(args[1:])
		case "reset":
			return runReset(args[1:])
		case "serve":
			return runServe(args[1:])
		case "scale":
			return runScale(args[1:])
		case "suite":
			return runSuiteGen(args[1:])
		}
	}

	fs := flag.NewFlagSet("kintsugi", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	root := fs.String("root", ".", "repo root")
	suiteDir := fs.String("suite", "", "train suite dir (default <root>/suites/train)")
	resultsDir := fs.String("results", "", "results dir (default <root>/agents/results)")
	var cycles, attackFanout int
	fs.IntVar(&cycles, "loops", 1, "number of generation loops to run")
	fs.IntVar(&cycles, "cycles", 1, "alias for --loops")
	fs.IntVar(&attackFanout, "agents", 3, "number of attack agents per loop (parallel)")
	fs.IntVar(&attackFanout, "attack-fanout", 3, "alias for --agents")
	attack := fs.Bool("attack", true, "run the attack fan-out each cycle")
	maxPatches := fs.Int("heal-patches", 8, "max patch proposals per heal cycle")
	maxModelCalls := fs.Int("heal-llm-calls", 10, "max model calls per heal patch attempt")
	attackModelCalls := fs.Int("attack-llm-calls", 12, "max model calls per attack attempt round")
	maxTokens := fs.Int("max-tokens", 32768, "max completion tokens per call (auto-retried doubled once on finish_reason=length)")
	temperature := fs.Float64("temperature", -1, "sampling temperature (-1 omits it)")
	branchPrefix := fs.String("branch-prefix", "kintsugi/gen", "branch prefix for the evolution chain")
	baseBranch := fs.String("base-branch", "main", "base branch for generation 1")
	spendCap := fs.Float64("spend-cap", 5, "stop when this run spends this many USD (0 = no cap)")
	plateau := fs.Int("plateau", 5, "stop after N consecutive cycles with no accepted patch and no admitted attack (0 = off)")
	maxErrors := fs.Int("max-errors", 3, "stop after N consecutive model errors (0 = off)")
	refactorEvery := fs.Int("refactor-every", 5, "every Nth cycle with a green suite runs a quality-only refactor generation (0 = off)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if cycles <= 0 {
		return fmt.Errorf("--loops must be > 0")
	}
	if attackFanout < 0 {
		return fmt.Errorf("--agents must be >= 0")
	}

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	cfg := runConfig{
		root:             absRoot,
		suiteDir:         *suiteDir,
		resultsDir:       *resultsDir,
		cycles:           cycles,
		attack:           *attack,
		attackFanout:     attackFanout,
		maxPatches:       *maxPatches,
		maxModelCalls:    *maxModelCalls,
		attackModelCalls: *attackModelCalls,
		maxTokens:        *maxTokens,
		temperature:      *temperature,
		branchPrefix:     *branchPrefix,
		baseBranch:       *baseBranch,
		spendCap:         *spendCap,
		plateau:          *plateau,
		maxErrors:        *maxErrors,
		refactorEvery:    *refactorEvery,
	}
	if cfg.suiteDir == "" {
		cfg.suiteDir = filepath.Join(absRoot, "suites", "train")
	}
	if cfg.resultsDir == "" {
		cfg.resultsDir = filepath.Join(absRoot, "agents", "results")
	}
	return runCycles(cfg)
}

func runCycles(cfg runConfig) error {
	client, err := newNexusClient()
	if err != nil {
		return err
	}
	ctx := context.Background()
	tr := &tools.InfraTools{Root: cfg.root}

	rs := &cycleRunState{AttackSeq: countProposalFiles(cfg.resultsDir)}

	fmt.Printf("== Kintsugi harness v3 (Google ADK Go v2) ==\nroot: %s\nsuite: %s\n", cfg.root, cfg.suiteDir)
	if filepath.Clean(cfg.suiteDir) != filepath.Join(cfg.root, "suites", "train") {
		fmt.Printf("[warning] custom -suite dir: admission always writes <root>/suites/train; use the default layout for admissions\n")
	}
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
	st, err := runCycleWorkflow(ctx, cfg, client, tr, bi, gen, attempt, rs.Accepted, rs.Failed, rs.AttackSeq, rs.AttackHistory, rs.NoAcceptStreak >= 2, refactorDue)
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

// countProposalFiles returns the number of attack proposal files already
// in the results proposals directory (continues attack sequence numbering
// across resumed runs).
func countProposalFiles(resultsDir string) int {
	entries, err := os.ReadDir(filepath.Join(resultsDir, "proposals"))
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "attack-") && strings.HasSuffix(e.Name(), ".json") {
			n++
		}
	}
	return n
}
