package orchestrate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// LoopOptions configures one orchestrate loop invocation.
type LoopOptions struct {
	Root            string
	HealConcurrency int
	Budget          string
	Admission       string
	AttackRate      float64
}

// FailureCluster groups failures by (invariant, prefix shape).
type FailureCluster struct {
	Invariant   string   `json:"invariant"`
	PrefixShape string   `json:"prefix_shape"`
	Schedules   []string `json:"schedules"`
}

// GenerationOutcome is one generation's deterministic summary.
type GenerationOutcome struct {
	Generation    int              `json:"generation"`
	Total         int              `json:"total"`
	PassedBefore  int              `json:"passed_before"`
	Failures      int              `json:"failures"`
	Clusters      []FailureCluster `json:"clusters"`
	PatchesScored int              `json:"patches_scored"`
	PatchAccepted bool             `json:"patch_accepted"`
	PatchDiffHash string           `json:"patch_diff_hash,omitempty"`
	PassedAfter   int              `json:"passed_after"`
	Admitted      []string         `json:"admitted,omitempty"`
	StopReason    string           `json:"stop_reason,omitempty"`
}

// LoopResult is the result of one orchestrate loop run.
type LoopResult struct {
	Admission   string              `json:"admission"`
	Generations []GenerationOutcome `json:"generations"`
	Merged      bool                `json:"merged"`
}

// Loop runs generations deterministically: suite -> failure clusters ->
// candidate patches (proposals/patches/*.diff) -> select best -> merge ->
// consume attack proposals -> admit -> next generation.
func Loop(opts LoopOptions) (LoopResult, error) {
	if opts.Root == "" {
		opts.Root = "."
	}
	if opts.HealConcurrency <= 0 {
		opts.HealConcurrency = 1
	}
	if opts.Admission == "" {
		opts.Admission = "live"
	}
	maxGen, err := parseBudget(opts.Budget)
	if err != nil {
		return LoopResult{}, err
	}
	res := LoopResult{Admission: opts.Admission, Generations: []GenerationOutcome{}}

	for gen := 1; gen <= maxGen; gen++ {
		_, schedules, err := loadSuite(opts.Root, "train")
		if err != nil {
			return LoopResult{}, err
		}
		outcomes, err := runSuiteCurrent(opts.Root, schedules)
		if err != nil {
			return LoopResult{}, err
		}
		out := GenerationOutcome{
			Generation: gen,
			Total:      len(outcomes),
			Clusters:   []FailureCluster{},
		}
		var failures []ScheduleOutcome
		for _, o := range outcomes {
			if o.Pass {
				out.PassedBefore++
			} else {
				failures = append(failures, o)
			}
		}
		out.Failures = len(failures)
		out.Clusters = clusterFailures(failures)
		out.PassedAfter = out.PassedBefore

		if len(failures) == 0 {
			out.StopReason = "suite passed"
			res.Generations = append(res.Generations, out)
			_ = appendGenerationRecord(opts.Root, out)
			break
		}

		// Dispatch heal candidates from the deterministic candidate queue.
		candidates, err := candidateDiffFiles(opts.Root)
		if err != nil {
			return LoopResult{}, err
		}
		type scoredCandidate struct {
			path   string
			result PatchResult
		}
		var scored []scoredCandidate
		for _, path := range candidates {
			pr, err := EvaluatePatch(PatchOptions{Root: opts.Root, DiffPath: path, Suite: "train"})
			if err != nil {
				return LoopResult{}, err
			}
			scored = append(scored, scoredCandidate{path: path, result: pr})
			out.PatchesScored++
		}

		var best *scoredCandidate
		for i := range scored {
			c := &scored[i]
			if !c.result.OK() || len(c.result.Improved) == 0 {
				continue
			}
			if best == nil ||
				c.result.Passed > best.result.Passed ||
				(c.result.Passed == best.result.Passed && c.result.DiffHash < best.result.DiffHash) {
				best = c
			}
		}
		if best == nil {
			out.StopReason = "no acceptable patch"
		} else {
			p, err := parsePatchFile(best.path)
			if err != nil {
				return LoopResult{}, err
			}
			if _, err := p.applyTo(opts.Root); err != nil {
				return LoopResult{}, fmt.Errorf("merge patch: %w", err)
			}
			out.PatchAccepted = true
			out.PatchDiffHash = best.result.DiffHash
			out.PassedAfter = best.result.Passed
			res.Merged = true
		}

		// Consume attack proposals according to the admission mode.
		admitted, err := consumeProposals(opts.Root, opts.Admission, gen)
		if err != nil {
			return LoopResult{}, err
		}
		out.Admitted = admitted

		if best == nil {
			res.Generations = append(res.Generations, out)
			_ = appendGenerationRecord(opts.Root, out)
			break
		}
		if gen == maxGen {
			out.StopReason = "budget exhausted"
		}
		res.Generations = append(res.Generations, out)
		_ = appendGenerationRecord(opts.Root, out)
	}
	return res, nil
}

func parseBudget(budget string) (int, error) {
	budget = strings.TrimSpace(budget)
	if budget == "" {
		return 1, nil
	}
	if n, err := strconv.Atoi(budget); err == nil {
		if n <= 0 {
			return 0, fmt.Errorf("budget must be > 0")
		}
		return n, nil
	}
	if strings.HasPrefix(budget, "generations=") {
		n, err := strconv.Atoi(strings.TrimPrefix(budget, "generations="))
		if err == nil && n > 0 {
			return n, nil
		}
	}
	return 0, fmt.Errorf("invalid budget %q (want a positive generation count)", budget)
}

func runSuiteCurrent(root string, schedules []suiteSchedule) ([]ScheduleOutcome, error) {
	tmp, err := os.MkdirTemp("", "kintsugi-loop-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	bin := filepath.Join(tmp, "kintsugi")
	if buildOut, err := buildBinary(findGo(), root, bin); err != nil {
		return nil, fmt.Errorf("build current store: %s", truncate(buildOut, 800))
	}
	return runSuiteWithBinary(bin, root, schedules)
}

func clusterFailures(failures []ScheduleOutcome) []FailureCluster {
	type key struct {
		invariant string
		prefix    string
	}
	groups := map[key][]string{}
	for _, f := range failures {
		inv := f.Invariant
		if inv == "" {
			inv = "unknown"
		}
		k := key{invariant: inv, prefix: f.PrefixShape}
		groups[k] = append(groups[k], f.Schedule)
	}
	clusters := make([]FailureCluster, 0, len(groups))
	for k, schedules := range groups {
		sort.Strings(schedules)
		clusters = append(clusters, FailureCluster{
			Invariant:   k.invariant,
			PrefixShape: k.prefix,
			Schedules:   schedules,
		})
	}
	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].Invariant != clusters[j].Invariant {
			return clusters[i].Invariant < clusters[j].Invariant
		}
		return clusters[i].PrefixShape < clusters[j].PrefixShape
	})
	return clusters
}

func candidateDiffFiles(root string) ([]string, error) {
	dir := filepath.Join(root, "proposals", "patches")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".diff") {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Strings(out)
	return out, nil
}

func consumeProposals(root, admission string, generation int) ([]string, error) {
	if admission == "frozen" {
		return nil, nil
	}
	dir := filepath.Join(root, "proposals")
	if admission == "bank" {
		dir = filepath.Join(root, "proposals", "bank")
	}
	paths, err := scheduleFiles(dir)
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	ar, err := Admit(AdmitOptions{Root: root, Proposals: dir, Generation: generation})
	if err != nil {
		return nil, err
	}
	return ar.Admitted, nil
}

func appendGenerationRecord(root string, out GenerationOutcome) error {
	dir := filepath.Join(root, "agents", "results")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "generations.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(raw, '\n'))
	return err
}
