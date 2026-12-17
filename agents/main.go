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
// Subcommands: report, reset, serve.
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

	accepted := []acceptedNote{}
	failed := []failedNote{}
	attackSeq := 0

	fmt.Printf("== Kintsugi harness v3 (Google ADK Go v2) ==\nroot: %s\nsuite: %s\n", cfg.root, cfg.suiteDir)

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

		st, err := runCycleWorkflow(ctx, cfg, client, tr, bi, gen, accepted, failed, attackSeq)
		if err != nil {
			_ = cleanupFailedCycle(bi)
			return err
		}
		accepted = st.Accepted
		failed = st.Failed
		attackSeq = st.AttackSeq
		if !st.Heal.Accepted {
			break
		}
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
		out[r.Schedule] = r.Pass
	}
	return out
}
