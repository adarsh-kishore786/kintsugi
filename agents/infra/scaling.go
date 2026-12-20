package infra

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/tools"
)

type scaleArmResult struct {
	Fanout        int     `json:"fanout"`
	WallBudget    string  `json:"wallBudget"`
	WallElapsed   string  `json:"wallElapsed"`
	Cycles        int     `json:"cycles"`
	Admitted      int     `json:"attackAdmitted"`
	AcceptedFixes int     `json:"acceptedFixes"`
	FinalBranch   string  `json:"finalBranch"`
	FinalPassed   int     `json:"finalPassed"`
	FinalTotal    int     `json:"finalTotal"`
	ModelCalls    int     `json:"modelCalls"`
	CostUSD       float64 `json:"costUsd"`
	Error         string  `json:"error,omitempty"`
}

// runScale runs the pre-registered scaling experiment: attack fan-out
// arms {1,5,25} at a fixed wall clock, isolated scale-c<N> branch chains
// and per-arm results dirs. Heal stays fixed (one bounded-turn agent).
func runScale(args []string) error {
	fs := flag.NewFlagSet("scale", flag.ExitOnError)
	root := fs.String("root", ".", "repo root")
	suiteDir := fs.String("suite", "", "train suite dir")
	resultsDir := fs.String("results", "", "results root (default <root>/agents/results)")
	fanouts := fs.String("fanouts", "1,5,25", "comma-separated attack fan-out arms")
	wall := fs.Duration("wall", 10*time.Minute, "fixed wall clock per arm")
	attack := fs.Bool("attack", true, "run attack fan-out")
	maxPatches := fs.Int("heal-patches", 8, "max patch proposals per heal cycle")
	maxModelCalls := fs.Int("heal-llm-calls", 10, "max model calls per heal patch attempt")
	attackModelCalls := fs.Int("attack-llm-calls", 12, "max model calls per attack attempt round")
	maxTokens := fs.Int("max-tokens", 32768, "max completion tokens per call")
	temperature := fs.Float64("temperature", -1, "sampling temperature (-1 omits it)")
	maxCycles := fs.Int("max-cycles", 50, "max cycles per arm")
	baseBranch := fs.String("base-branch", "main", "base branch for generation 1")
	_ = fs.Parse(args)

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if *suiteDir == "" {
		*suiteDir = filepath.Join(absRoot, "suites", "train")
	}
	if *resultsDir == "" {
		*resultsDir = filepath.Join(absRoot, "agents", "results")
	}

	var arms []int
	for _, part := range strings.Split(*fanouts, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 {
			return fmt.Errorf("scale: invalid fan-out %q", part)
		}
		arms = append(arms, n)
	}
	if len(arms) == 0 {
		return fmt.Errorf("scale: no fan-out arms")
	}

	client, err := newNexusClient()
	if err != nil {
		return err
	}
	ctx := context.Background()

	scaleDir := filepath.Join(*resultsDir, "scale")
	if err := os.MkdirAll(scaleDir, 0o755); err != nil {
		return err
	}
	summaryPath := filepath.Join(scaleDir, "summary.jsonl")
	_ = os.Remove(summaryPath)

	fmt.Printf("== Kintsugi scaling experiment ==\narms=%v wall=%s suite=%s\n", arms, wall.String(), *suiteDir)

	var rows []scaleArmResult
	for _, fanout := range arms {
		armDir := filepath.Join(scaleDir, fmt.Sprintf("c%d", fanout))
		// Each arm runs in its own clone of the repo so branches, worktrees,
		// suites/train, proposals/ and the manifest are fully isolated.
		armRoot := filepath.Join(armDir, "repo")
		_ = os.RemoveAll(armRoot)
		if _, err := runGit(absRoot, "clone", "--quiet", absRoot, armRoot); err != nil {
			return fmt.Errorf("scale: clone arm root: %w", err)
		}
		for _, key := range []string{"user.email", "user.name"} {
			if v, err := runGit(absRoot, "config", key); err == nil && v != "" {
				_, _ = runGit(armRoot, "config", key, v)
			}
		}
		armSuite := filepath.Join(armRoot, "suites", "train")
		if *suiteDir != filepath.Join(absRoot, "suites", "train") {
			if err := copyDirSimple(*suiteDir, armSuite); err != nil {
				return fmt.Errorf("scale: copy suite into arm: %w", err)
			}
		}
		armResults := filepath.Join(armRoot, "agents", "results")
		armTools := &tools.InfraTools{Root: armRoot}
		armCfg := runConfig{
			root:             armRoot,
			suiteDir:         armSuite,
			resultsDir:       armResults,
			attack:           *attack,
			attackFanout:     fanout,
			maxPatches:       *maxPatches,
			maxModelCalls:    *maxModelCalls,
			attackModelCalls: *attackModelCalls,
			maxTokens:        *maxTokens,
			temperature:      *temperature,
			branchPrefix:     fmt.Sprintf("scale-c%d", fanout),
			baseBranch:       *baseBranch,
		}
		os.MkdirAll(armDir, 0o755)
		rs := &cycleRunState{}
		row := scaleArmResult{Fanout: fanout, WallBudget: wall.String()}
		start := time.Now()
		for c := 0; c < *maxCycles; c++ {
			if c > 0 && time.Since(start) >= *wall {
				break
			}
			st, _, _, err := runOneCycle(ctx, armCfg, client, armTools, rs, c+1)
			if err != nil {
				row.Error = err.Error()
				break
			}
			row.Cycles++
			row.Admitted += st.AttackAdmitted
			row.AcceptedFixes = len(st.Accepted)
			row.FinalBranch = st.Branch.Branch
			row.FinalPassed = st.PassedBefore
			if st.Heal.Accepted {
				row.FinalPassed = st.Heal.Outcome.SuitePassed
			}
			row.FinalTotal = st.Total
			if !st.Heal.Accepted {
				break
			}
		}
		row.WallElapsed = time.Since(start).Round(time.Millisecond).String()
		if data, err := loadReportData(armResults); err == nil {
			row.ModelCalls = data.TotalCalls
			row.CostUSD = data.TotalCostUSD
		}
		rows = append(rows, row)
		if err := appendJSONLine(summaryPath, row); err != nil {
			return err
		}
		printScaleRow(row)
	}
	_ = rows
	fmt.Printf("\nsummary: %s\n", summaryPath)
	return nil
}

// copyDirSimple copies regular files from src to dst (used to seed a
// custom suite into a cloned scaling arm).
func copyDirSimple(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func printScaleRow(r scaleArmResult) {
	status := fmt.Sprintf("passed=%d/%d cycles=%d admitted=%d fixes=%d wall=%s calls=%d cost=$%.4f",
		r.FinalPassed, r.FinalTotal, r.Cycles, r.Admitted, r.AcceptedFixes, r.WallElapsed, r.ModelCalls, r.CostUSD)
	if r.Error != "" {
		status += " ERROR: " + truncate(r.Error, 160)
	}
	fmt.Printf("[arm fanout=%d] %s\n", r.Fanout, status)
}
