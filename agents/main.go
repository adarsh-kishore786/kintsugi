// Command agents is the Kintsugi attack/heal harness.
//
// Two adversarial loops over the frozen testbed:
//
//	HEAL   failure classes -> heal agent (one auto call per candidate,
//	       one retry round with execution feedback) -> patch -> cascade
//	       (apply+build -> target seed -> full suite) -> regression gate
//	       -> merge accepted patch into store/.
//
//	ATTACK attack agent proposes a NEW schedule (mechanism first, then
//	       schedule JSON) -> validated -> run against the current store
//	       -> violating schedules are admitted to the train suite,
//	       near-misses go to the near-miss pool.
//
// Everything except the model calls is deterministic Go. Runtime
// artifacts (attempts log, admitted schedules) stay under agents/.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/agents/devcheck"
	"github.com/adarsh-kishore786/kintsugi/sim"
)

type config struct {
	root        string
	suiteDir    string
	resultsDir  string
	generations int
	k           int
	attack      bool
	retry       bool
	commit      bool
	maxTokens   int
	temperature float64
}

func main() {
	root := flag.String("root", ".", "repo root")
	suiteDir := flag.String("suite", "", "train suite dir (default <root>/agents/suite/train)")
	resultsDir := flag.String("results", "", "results dir (default <root>/agents/results)")
	generations := flag.Int("generations", 3, "max heal generations")
	k := flag.Int("k", 1, "heal slots per failure class")
	attack := flag.Bool("attack", true, "run the attack loop after each accepted heal")
	retry := flag.Bool("retry", true, "one retry round per slot with execution feedback")
	commit := flag.Bool("commit", true, "git commit accepted patches to store/")
	maxTokens := flag.Int("max-tokens", 8192, "max completion tokens per call")
	temperature := flag.Float64("temperature", -1, "sampling temperature (-1 omits it)")
	flag.Parse()

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fatal(err)
	}
	cfg := config{
		root:        absRoot,
		suiteDir:    *suiteDir,
		resultsDir:  *resultsDir,
		generations: *generations,
		k:           *k,
		attack:      *attack,
		retry:       *retry,
		commit:      *commit,
		maxTokens:   *maxTokens,
		temperature: *temperature,
	}
	if cfg.suiteDir == "" {
		cfg.suiteDir = filepath.Join(absRoot, "agents", "suite", "train")
	}
	if cfg.resultsDir == "" {
		cfg.resultsDir = filepath.Join(absRoot, "agents", "results")
	}
	if err := runDemo(cfg); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "kintsugi-agents:", err)
	os.Exit(1)
}

func runDemo(cfg config) error {
	client, err := newNexusClient()
	if err != nil {
		return err
	}
	ctx := context.Background()

	suitePaths, err := suiteFiles(cfg.suiteDir)
	if err != nil {
		return err
	}
	if len(suitePaths) == 0 {
		return fmt.Errorf("no schedules in %s", cfg.suiteDir)
	}
	fmt.Printf("== Kintsugi harness ==\nroot:  %s\nsuite: %s (%d schedules)\n\n", cfg.root, cfg.suiteDir, len(suitePaths))

	results, evalMs, err := evaluateCurrent(cfg.root, suitePaths)
	if err != nil {
		return err
	}
	passed := countPassed(results)
	fmt.Printf("[suite] current store: %d/%d pass (%dms)\n", passed, len(results), evalMs)

	var acceptedLog []acceptedSummary
	prevPassing := passingSet(results)
	prevPassed := passed
	attackSeq := 0
	attemptSeq := 0

	for gen := 1; gen <= cfg.generations; gen++ {
		failures := groupFailures(results)
		if len(failures) == 0 {
			fmt.Printf("[gen %d] suite passes; nothing to heal\n", gen)
			break
		}
		classInv := pickClass(failures)
		target := failures[classInv][0]
		targetPath := filepath.Join(cfg.suiteDir, target.Schedule)
		fmt.Printf("\n[gen %d] %d/%d pass — failure class %s (%d schedules), target %s\n",
			gen, prevPassed, len(results), classInv, len(failures[classInv]), target.Schedule)

		healed := false
		for slot := 0; slot < cfg.k && !healed; slot++ {
			maxRounds := 1
			if cfg.retry {
				maxRounds = 2
			}
			var retryInfo *retryInfo
			for round := 0; round < maxRounds; round++ {
				attemptSeq++
				attemptID := fmt.Sprintf("heal-g%d-s%d-r%d", gen, slot, round)
				accepted, newResults, rec, err := healOnce(ctx, client, cfg, healInput{
					Root:      cfg.root,
					ClassID:   classInv,
					Invariant: classInv,
					Target:    target,
					Accepted:  acceptedLog,
					Retry:     retryInfo,
					Slot:      slot,
				}, targetPath, suitePaths, prevPassing, prevPassed, attemptID)
				if err != nil {
					return err
				}
				rec.Generation = gen
				rec.Slot = slot
				rec.RetryRound = round
				rec.ClassID = classInv
				rec.Invariant = classInv
				rec.Target = target.Schedule
				if err := appendAttempt(cfg.resultsDir, rec); err != nil {
					return err
				}
				printHealAttempt(rec)
				if accepted {
					acceptedLog = append(acceptedLog, acceptedSummary{
						AttemptID: attemptID,
						Invariant: classInv,
						Summary:   fmt.Sprintf("changed %s (patch %s)", strings.Join(changedFilesOf(rec), ", "), rec.DiffHash),
					})
					results = newResults
					prevPassed = countPassed(results)
					prevPassing = passingSet(results)
					healed = true
					break
				}
				ri := retryInfoFrom(rec, round+1)
				retryInfo = &ri
			}
		}
		if !healed {
			fmt.Printf("[gen %d] no acceptable patch; stopping\n", gen)
			break
		}

		if cfg.attack {
			attackSeq++
			attemptSeq++
			admitted, res, rec, err := attackOnce(ctx, client, cfg, gen, attackSeq, attemptSeq)
			if err != nil {
				fmt.Printf("[attack] error: %v\n", err)
			} else {
				rec.Generation = gen
				rec.Mode = "M1-hypothesis"
				rec.AttemptID = fmt.Sprintf("attack-g%d-%03d", gen, attackSeq)
				if err := appendAttempt(cfg.resultsDir, rec); err != nil {
					return err
				}
				printAttackAttempt(rec)
				if admitted && res != nil {
					results = append(results, *res)
					suitePaths = append(suitePaths, filepath.Join(cfg.suiteDir, res.Schedule))
					sort.Strings(suitePaths)
					prevPassed = countPassed(results)
					prevPassing = passingSet(results)
				}
			}
		}
	}

	finalPassed := countPassed(results)
	fmt.Printf("\n[final] suite %d/%d pass; %d attempts logged to %s\n",
		finalPassed, len(results), attemptSeq, filepath.Join(cfg.resultsDir, "attempts.jsonl"))
	return nil
}

// healOnce runs one model call + cascade for a heal candidate.
func healOnce(ctx context.Context, client *nexusClient, cfg config, in healInput, targetPath string, suitePaths []string, prevPassing map[string]bool, prevPassed int, attemptID string) (bool, []scheduleResult, attemptRecord, error) {
	rec := attemptRecord{AttemptID: attemptID, Kind: "heal", Model: "auto"}
	messages, err := buildHealMessages(in)
	if err != nil {
		return false, nil, rec, err
	}
	res, err := client.Chat(ctx, messages, cfg.maxTokens, cfg.temperature)
	if err != nil {
		rec.Error = err.Error()
		return false, nil, rec, nil
	}
	rec.ModelServed = res.Model
	rec.PromptTokens = res.PromptTokens
	rec.CompTokens = res.CompletionTokens
	rec.CostUSD = res.CostUSD
	rec.LatencyMs = res.LatencyMs
	rec.Patch = res.Content

	p, err := parsePatch(res.Content)
	if err != nil {
		rec.Rejection = "patch_parse"
		rec.Detail = err.Error()
		return false, nil, rec, nil
	}
	rec.DiffHash = patchHash(p)

	outcome, err := evaluateCandidate(cfg.root, suitePaths, targetPath, p)
	if err != nil {
		rec.Error = err.Error()
		return false, nil, rec, nil
	}
	rec.ApplyOK = outcome.ApplyOK
	rec.CompileOK = outcome.CompileOK
	rec.TargetPass = outcome.TargetPass
	rec.ApplyMs = outcome.ApplyMs
	rec.BuildMs = outcome.BuildMs
	rec.VerifyMs = outcome.VerifyMs
	rec.SuitePassed = outcome.SuitePassed
	rec.SuiteTotal = outcome.SuiteTotal
	rec.Detail = outcome.Detail

	regressionOK := true
	rejection := outcome.RejectionReason
	if outcome.CompileOK && outcome.TargetPass && len(outcome.Results) > 0 {
		for name := range prevPassing {
			if !passingSet(outcome.Results)[name] {
				regressionOK = false
				rejection = "regression"
				rec.Detail = fmt.Sprintf("previously passing schedule %s now fails", name)
				break
			}
		}
		if regressionOK && outcome.SuitePassed <= prevPassed {
			rejection = "no_improvement"
		}
	}
	rec.RegressionOK = regressionOK
	rec.Rejection = rejection
	accepted := outcome.ApplyOK && outcome.CompileOK && outcome.TargetPass && regressionOK && outcome.SuitePassed > prevPassed
	rec.Accepted = accepted

	if !accepted {
		return false, nil, rec, nil
	}

	// Merge: apply the accepted patch to the real store/ and commit it.
	changed, err := p.applyToDir(cfg.root)
	if err != nil {
		rec.Accepted = false
		rec.Rejection = "merge_failed"
		rec.Detail = err.Error()
		return false, nil, rec, nil
	}
	rec.ChangedFiles = changed
	if cfg.commit {
		sha, err := commitStore(cfg.root, attemptID, in.Invariant, outcome.SuitePassed, outcome.SuiteTotal)
		if err != nil {
			fmt.Printf("[heal] warning: git commit failed: %v\n", err)
		} else {
			rec.Commit = sha
		}
	}
	return true, outcome.Results, rec, nil
}

func retryInfoFrom(rec attemptRecord, nextRound int) retryInfo {
	failure := rec.Rejection
	if rec.Error != "" {
		failure = "model error: " + rec.Error
	}
	if rec.Detail != "" {
		failure += ": " + rec.Detail
	}
	return retryInfo{PriorPatch: rec.Patch, Failure: failure, Round: nextRound}
}

func printHealAttempt(rec attemptRecord) {
	if rec.Error != "" {
		fmt.Printf("[heal] %s model=%s ERROR: %s\n", rec.AttemptID, rec.ModelServed, rec.Error)
		return
	}
	status := "REJECTED"
	if rec.Accepted {
		status = "ACCEPTED"
	}
	fmt.Printf("[heal] %s model=%s latency=%.1fs tokens=%d/%d cost=$%.5f\n",
		rec.AttemptID, rec.ModelServed, float64(rec.LatencyMs)/1000, rec.PromptTokens, rec.CompTokens, rec.CostUSD)
	fmt.Printf("       apply=%v(%dms) build=%v(%dms) target=%v verify=%dms suite=%d/%d regression=%v → %s",
		rec.ApplyOK, rec.ApplyMs, rec.CompileOK, rec.BuildMs, rec.TargetPass, rec.VerifyMs,
		rec.SuitePassed, rec.SuiteTotal, rec.RegressionOK, status)
	if rec.Rejection != "" {
		fmt.Printf(" (%s)", rec.Rejection)
	}
	if rec.Detail != "" {
		fmt.Printf(" — %s", truncate(rec.Detail, 200))
	}
	if rec.Commit != "" {
		fmt.Printf(" [commit %s]", rec.Commit)
	}
	fmt.Println()
}

type attackProposal struct {
	Hypothesis        string          `json:"hypothesis"`
	TargetedInvariant string          `json:"targeted_invariant"`
	Schedule          json.RawMessage `json:"schedule"`
}

func attackOnce(ctx context.Context, client *nexusClient, cfg config, gen, seq, _ int) (bool, *scheduleResult, attemptRecord, error) {
	rec := attemptRecord{Kind: "attack", Model: "auto"}

	entries, err := loadSuiteEntries(cfg.suiteDir)
	if err != nil {
		return false, nil, rec, err
	}
	messages, err := buildAttackMessages(attackInput{Root: cfg.root, Suite: entries, Generation: gen})
	if err != nil {
		return false, nil, rec, err
	}
	res, err := client.Chat(ctx, messages, cfg.maxTokens, cfg.temperature)
	if err != nil {
		rec.Error = err.Error()
		return false, nil, rec, nil
	}
	rec.ModelServed = res.Model
	rec.PromptTokens = res.PromptTokens
	rec.CompTokens = res.CompletionTokens
	rec.CostUSD = res.CostUSD
	rec.LatencyMs = res.LatencyMs
	rec.Patch = res.Content

	prop, err := parseAttackProposal(res.Content)
	if err != nil {
		rec.Rejection = "proposal_parse"
		rec.Detail = err.Error()
		return false, nil, rec, nil
	}
	rec.Hypothesis = prop.Hypothesis
	rec.Invariant = prop.TargetedInvariant

	var sched sim.Schedule
	if err := json.Unmarshal(prop.Schedule, &sched); err != nil {
		rec.Rejection = "invalid_schedule"
		rec.Detail = err.Error()
		return false, nil, rec, nil
	}
	if err := devcheck.Validate(sched); err != nil {
		rec.Rejection = "invalid_schedule"
		rec.Detail = err.Error()
		return false, nil, rec, nil
	}

	name := fmt.Sprintf("attack-%03d.json", seq)
	path := filepath.Join(cfg.suiteDir, name)
	raw, err := json.MarshalIndent(sched, "", "  ")
	if err != nil {
		return false, nil, rec, err
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return false, nil, rec, err
	}
	rec.ScheduleFile = name
	rec.ScheduleJSON = string(raw)

	results, _, err := evaluateCurrent(cfg.root, []string{path})
	if err != nil {
		rec.Error = err.Error()
		return false, nil, rec, err
	}
	if len(results) != 1 {
		return false, nil, rec, fmt.Errorf("attack eval returned %d results", len(results))
	}
	r := results[0]
	rec.SuiteTotal = 1
	if r.Pass {
		// Near miss: keep it out of the train suite, park it in nearmiss/.
		nearDir := filepath.Join(filepath.Dir(cfg.suiteDir), "nearmiss")
		_ = os.MkdirAll(nearDir, 0o755)
		_ = os.Rename(path, filepath.Join(nearDir, name))
		rec.Rejection = "no_violation"
		rec.Detail = "schedule passed on current store"
		return false, nil, rec, nil
	}
	rec.Violation = true
	rec.Accepted = true
	rec.Invariant = r.Invariant
	rec.SuitePassed = 0
	rec.Detail = fmt.Sprintf("%s op=%d trace_line=%d: %s", r.Invariant, r.Op, r.TraceLine, r.Detail)
	return true, &r, rec, nil
}

func printAttackAttempt(rec attemptRecord) {
	if rec.Error != "" {
		fmt.Printf("[attack] %s model=%s ERROR: %s\n", rec.AttemptID, rec.ModelServed, rec.Error)
		return
	}
	fmt.Printf("[attack] %s model=%s latency=%.1fs tokens=%d/%d\n",
		rec.AttemptID, rec.ModelServed, float64(rec.LatencyMs)/1000, rec.PromptTokens, rec.CompTokens)
	if rec.Hypothesis != "" {
		fmt.Printf("         hypothesis: %s\n", truncate(rec.Hypothesis, 240))
	}
	if rec.Violation {
		fmt.Printf("         schedule %s valid → VIOLATION %s → ADMITTED\n", rec.ScheduleFile, truncate(rec.Detail, 180))
	} else if rec.Rejection != "" {
		fmt.Printf("         rejected (%s): %s\n", rec.Rejection, truncate(rec.Detail, 180))
	} else {
		fmt.Printf("         schedule %s valid → no violation (near-miss)\n", rec.ScheduleFile)
	}
}

func parseAttackProposal(content string) (attackProposal, error) {
	text := strings.ReplaceAll(content, "\r\n", "\n")
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return attackProposal{}, fmt.Errorf("no JSON object in response")
	}
	obj := text[start : end+1]
	var prop attackProposal
	if err := json.Unmarshal([]byte(obj), &prop); err != nil {
		return attackProposal{}, fmt.Errorf("proposal JSON: %w", err)
	}
	if len(prop.Schedule) == 0 {
		return attackProposal{}, fmt.Errorf("proposal has no schedule")
	}
	return prop, nil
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

func groupFailures(results []scheduleResult) map[string][]scheduleResult {
	out := map[string][]scheduleResult{}
	for _, r := range results {
		if r.Pass {
			continue
		}
		inv := r.Invariant
		if inv == "" {
			inv = "unknown"
		}
		out[inv] = append(out[inv], r)
	}
	return out
}

func pickClass(failures map[string][]scheduleResult) string {
	for _, inv := range invariantOrder {
		if len(failures[inv]) > 0 {
			return inv
		}
	}
	names := make([]string, 0, len(failures))
	for k := range failures {
		names = append(names, k)
	}
	sort.Strings(names)
	return names[0]
}

func countPassed(results []scheduleResult) int {
	n := 0
	for _, r := range results {
		if r.Pass {
			n++
		}
	}
	return n
}

func passingSet(results []scheduleResult) map[string]bool {
	out := map[string]bool{}
	for _, r := range results {
		out[r.Schedule] = r.Pass
	}
	return out
}

func commitStore(root, attemptID, invariant string, passed, total int) (string, error) {
	add := exec.Command("git", "-C", root, "add", "store")
	if out, err := add.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git add: %v: %s", err, strings.TrimSpace(string(out)))
	}
	msg := fmt.Sprintf("store: accept %s (%s) — suite %d/%d\n\nAccepted by the Kintsugi harness. Attempt log: agents/results/attempts.jsonl", attemptID, invariant, passed, total)
	commit := exec.Command("git", "-C", root, "commit", "-m", msg)
	if out, err := commit.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git commit: %v: %s", err, strings.TrimSpace(string(out)))
	}
	rev := exec.Command("git", "-C", root, "rev-parse", "--short", "HEAD")
	out, err := rev.Output()
	if err != nil {
		return "committed", nil
	}
	return strings.TrimSpace(string(out)), nil
}

// changedFilesOf reconstructs changed file names from the raw patch text
// for the one-line accepted summary.
func changedFilesOf(rec attemptRecord) []string {
	var files []string
	seen := map[string]bool{}
	for _, line := range strings.Split(rec.Patch, "\n") {
		t := strings.TrimSpace(strings.Trim(line, "*"))
		upper := strings.ToUpper(t)
		if strings.HasPrefix(upper, "FILE:") || strings.HasPrefix(upper, "FILE :") {
			f := strings.TrimSpace(t[len("FILE:"):])
			f = strings.Trim(f, "`\"'")
			if f != "" && !seen[f] {
				seen[f] = true
				files = append(files, f)
			}
		}
	}
	if len(files) == 0 {
		return []string{"store/"}
	}
	return files
}
