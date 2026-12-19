package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/adarsh-kishore786/kintsugi/agents/tools"
	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
)

// agentMetrics is the evaluation snapshot for one results directory.
type agentMetrics struct {
	GeneratedAt  string           `json:"generatedAt"`
	ResultsDir   string           `json:"resultsDir"`
	Attack       attackMetrics    `json:"attack"`
	Heal         healMetrics      `json:"heal"`
	Mitigation   mitigationMetric `json:"mitigation"`
	Heldout      heldoutMetrics   `json:"heldout"`
	Growth       growthMetrics    `json:"growth"`
	Efficiency   efficiencyMetric `json:"efficiency"`
	ModelRouting map[string]int   `json:"modelRouting,omitempty"`
}

type attackMetrics struct {
	ModelCalls           int                 `json:"modelCalls"`
	ValidProposals       int                 `json:"validProposals"`
	Admitted             int                 `json:"admitted"`
	SuccessRate          float64             `json:"successRate"`
	SuccessRatePerCall   float64             `json:"successRatePerCall"`
	Outcomes             map[string]int      `json:"outcomes"`
	DuplicateRate        float64             `json:"duplicateRate"`
	NearMissRate         float64             `json:"nearMissRate"`
	InvalidRate          float64             `json:"invalidRate"`
	UniqueInvariants     int                 `json:"uniqueInvariants"`
	InvariantCoverage    float64             `json:"invariantCoverage"`
	UniqueCells          int                 `json:"uniqueCells"`
	UniqueFailureClasses int                 `json:"uniqueFailureClasses"`
	NovelClassRate       float64             `json:"novelClassRate"`
	PerCycle             []attackCycleMetric `json:"perCycle"`
	WithinLoop           loopDiversity       `json:"withinLoop"`
	AcrossLoop           loopDiversity       `json:"acrossLoop"`
}

type attackCycleMetric struct {
	Cycle             int     `json:"cycle"`
	ModelCalls        int     `json:"modelCalls"`
	Proposals         int     `json:"proposals"`
	Admitted          int     `json:"admitted"`
	SuccessRate       float64 `json:"successRate"`
	UniqueInvariants  int     `json:"uniqueInvariants"`
	UniqueFaultKinds  int     `json:"uniqueFaultKinds"`
	UniqueCells       int     `json:"uniqueCells"`
	UniqueHypotheses  int     `json:"uniqueHypotheses"`
	HypothesisJaccard float64 `json:"hypothesisJaccardDistance"`
	NovelCells        int     `json:"novelCells"`
}

type loopDiversity struct {
	MeanHypothesisJaccard   float64 `json:"meanHypothesisJaccardDistance"`
	UniqueHypothesisRate    float64 `json:"uniqueHypothesisRate"`
	MeanUniqueInvariants    float64 `json:"meanUniqueInvariants"`
	MeanUniqueFaultKinds    float64 `json:"meanUniqueFaultKinds"`
	MeanUniqueCells         float64 `json:"meanUniqueCells"`
	CrossCycleNovelCellRate float64 `json:"crossCycleNovelCellRate"`
}

type healMetrics struct {
	HealCycles          int               `json:"healCycles"`
	AcceptedCycles      int               `json:"acceptedCycles"`
	SuccessRate         float64           `json:"successRate"`
	RefactorCycles      int               `json:"refactorCycles"`
	RefactorAccepted    int               `json:"refactorAccepted"`
	PlausibleAt1        float64           `json:"plausibleAt1"`
	PatchAttemptsMean   float64           `json:"patchAttemptsMean"`
	PatchAttemptsMedian float64           `json:"patchAttemptsMedian"`
	TurnsMean           float64           `json:"turnsMean"`
	TurnsMedian         float64           `json:"turnsMedian"`
	TurnsP95            float64           `json:"turnsP95"`
	ToolCallsMean       float64           `json:"toolCallsMean"`
	Rejections          map[string]int    `json:"rejections"`
	AcceptedCycleDetail []healCycleMetric `json:"acceptedCycleDetail,omitempty"`
}

type healCycleMetric struct {
	Cycle         int     `json:"cycle"`
	PatchAttempts int     `json:"patchAttempts"`
	Turns         int     `json:"turns"`
	ToolCalls     int     `json:"toolCalls"`
	Failures      int     `json:"failures"`
	Healed        int     `json:"healed"`
	SuccessRate   float64 `json:"successRate"`
}

type mitigationMetric struct {
	AdmittedSchedules int      `json:"admittedSchedules"`
	Evaluated         bool     `json:"evaluated"`
	StoreDir          string   `json:"storeDir,omitempty"`
	Mitigated         int      `json:"mitigated"`
	MitigationRate    float64  `json:"mitigationRate"`
	StillFailing      []string `json:"stillFailing,omitempty"`
	InCycleFailures   int      `json:"inCycleFailures"`
	InCycleHealed     int      `json:"inCycleHealed"`
	InCycleHealRate   float64  `json:"inCycleHealRate"`
}

type heldoutMetrics struct {
	Generations      int     `json:"generations"`
	LastPassed       int     `json:"lastPassed"`
	LastTotal        int     `json:"lastTotal"`
	LastPassRate     float64 `json:"lastPassRate"`
	MeanDeltaPP      float64 `json:"meanDeltaPP"`
	MaxDeltaPP       float64 `json:"maxDeltaPP"`
	MinDeltaPP       float64 `json:"minDeltaPP"`
	RegressionEvents int     `json:"regressionEvents"`
}

type growthMetrics struct {
	Cycles        int     `json:"cycles"`
	Accepted      int     `json:"accepted"`
	FirstPassed   int     `json:"firstPassed"`
	LastPassed    int     `json:"lastPassed"`
	LastTotal     int     `json:"lastTotal"`
	LastPassRate  float64 `json:"lastPassRate"`
	GrowthPoints  int     `json:"growthPoints"`
	TotalFailures int     `json:"totalFailures"`
}

type efficiencyMetric struct {
	ModelCalls            int     `json:"modelCalls"`
	PromptTokens          int     `json:"promptTokens"`
	CompletionTokens      int     `json:"completionTokens"`
	CostUSD               float64 `json:"costUsd"`
	CostPerAdmittedAttack float64 `json:"costPerAdmittedAttack"`
	CostPerAcceptedHeal   float64 `json:"costPerAcceptedHeal"`
	CostPerCycle          float64 `json:"costPerCycle"`
	LastMsgsPerWrite      float64 `json:"lastMsgsPerWrite"`
	LastTicksToCommitP95  int64   `json:"lastTicksToCommitP95"`
	MeanMsgsPerWrite      float64 `json:"meanMsgsPerWrite"`
	TotalPatchProposals   int     `json:"totalPatchProposals"`
	TotalHealToolCalls    int     `json:"totalHealToolCalls"`
	MeanLatencyMsPerCall  float64 `json:"meanLatencyMsPerCall"`
	CostPerUniqueClass    float64 `json:"costPerUniqueFailureClass"`
}

// runMetrics is the `agents metrics` subcommand.
func runMetrics(args []string) error {
	fs := flag.NewFlagSet("metrics", flag.ExitOnError)
	root := fs.String("root", ".", "repo root")
	resultsDir := fs.String("results", "", "results dir (default <root>/agents/results)")
	suiteDir := fs.String("suite", "", "train suite dir (default <root>/suites/train)")
	storeDir := fs.String("store", "", "store dir to evaluate final mitigation (default: latest accepted archive snapshot)")
	eval := fs.Bool("eval", true, "evaluate admitted schedules against the final store (deterministic, no LLM)")
	out := fs.String("out", "", "metrics JSON output (default <results>/metrics.json)")
	_ = fs.Parse(args)

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if *resultsDir == "" {
		*resultsDir = filepath.Join(absRoot, "agents", "results")
	}
	if *suiteDir == "" {
		*suiteDir = filepath.Join(absRoot, "suites", "train")
	}
	m, err := computeMetrics(absRoot, *resultsDir, *suiteDir, *storeDir, *eval)
	if err != nil {
		return err
	}
	outPath := *out
	if outPath == "" {
		outPath = filepath.Join(*resultsDir, "metrics.json")
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(outPath, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	printMetrics(m)
	fmt.Printf("metrics: wrote %s\n", outPath)
	return nil
}

func computeMetrics(root, resultsDir, suiteDir, storeDir string, eval bool) (agentMetrics, error) {
	m := agentMetrics{
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		ResultsDir:   resultsDir,
		ModelRouting: map[string]int{},
	}
	var attacks []attemptRecord
	var heals []attemptRecord
	if err := readJSONLines(filepath.Join(resultsDir, "attempts.jsonl"), func(line []byte) error {
		var rec attemptRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			return nil
		}
		switch rec.Kind {
		case "attack":
			attacks = append(attacks, rec)
		case "heal":
			heals = append(heals, rec)
		}
		if rec.ModelServed != "" {
			m.ModelRouting[rec.ModelServed]++
		}
		return nil
	}); err != nil && !os.IsNotExist(err) {
		return m, err
	}
	var cycles []cycleRecord
	if err := readJSONLines(filepath.Join(resultsDir, "cycles.jsonl"), func(line []byte) error {
		var c cycleRecord
		if err := json.Unmarshal(line, &c); err != nil {
			return nil
		}
		cycles = append(cycles, c)
		return nil
	}); err != nil && !os.IsNotExist(err) {
		return m, err
	}

	computeAttackMetrics(&m, attacks)
	computeHealMetrics(&m, heals, cycles)
	computeMitigationMetrics(&m, root, suiteDir, storeDir, eval, attacks)
	computeHeldoutMetrics(&m, cycles)
	computeGrowthMetrics(&m, cycles)
	computeEfficiencyMetrics(&m, attacks, heals, cycles)
	return m, nil
}

// ---------------------------------------------------------------------
// Attack metrics
// ---------------------------------------------------------------------

func computeAttackMetrics(m *agentMetrics, rows []attemptRecord) {
	a := attackMetrics{Outcomes: map[string]int{}}
	a.ModelCalls = len(rows)
	type propInfo struct {
		cycle     int
		invariant string
		hyp       string
		norm      string
		cell      string
		hash      string
		admitted  bool
	}
	var props []propInfo
	cellSeen := map[string]int{} // cell -> first cycle seen
	invariantsHit := map[string]bool{}
	admittedCells := map[string]bool{}
	admittedInvs := map[string]bool{}
	novelAdmitted := 0
	admitted := 0
	duplicate := 0
	nearMiss := 0
	invalid := 0
	byCycle := map[int]*attackCycleMetric{}
	for _, r := range rows {
		outcome := classifyAttackOutcome(r)
		a.Outcomes[outcome]++
		cm := byCycle[r.Cycle]
		if cm == nil {
			cm = &attackCycleMetric{Cycle: r.Cycle}
			byCycle[r.Cycle] = cm
		}
		cm.ModelCalls++
		switch outcome {
		case "invalid":
			invalid++
		case "duplicate":
			duplicate++
		case "near_miss":
			nearMiss++
		}
		if r.ScheduleJSON == "" {
			continue
		}
		cell, hash, _ := scheduleDescriptor(r.Invariant, r.ScheduleJSON)
		if _, seen := cellSeen[cell]; !seen {
			cellSeen[cell] = r.Cycle
		}
		info := propInfo{cycle: r.Cycle, invariant: r.Invariant, hyp: r.Hypothesis, norm: normalizeHypothesis(r.Hypothesis), cell: cell, hash: hash, admitted: outcome == "admitted"}
		props = append(props, info)
		cm.Proposals++
		invariantsHit[r.Invariant] = true
		if outcome == "admitted" {
			admitted++
			cm.Admitted++
			admittedCells[cell] = true
			admittedInvs[r.Invariant] = true
			if cellSeen[cell] == r.Cycle {
				// first cycle this cell appeared; count as novel if no
				// earlier cycle had seen it
				novelAdmitted++
			}
		}
	}
	a.ValidProposals = len(props)
	a.Admitted = admitted
	a.SuccessRate = ratioInt(admitted, a.ValidProposals)
	a.SuccessRatePerCall = ratioInt(admitted, a.ModelCalls)
	a.DuplicateRate = ratioInt(duplicate, a.ValidProposals)
	a.NearMissRate = ratioInt(nearMiss, a.ValidProposals)
	a.InvalidRate = ratioInt(invalid, a.ModelCalls)
	a.UniqueInvariants = len(invariantsHit)
	a.InvariantCoverage = ratioInt(len(invariantsHit), len(invariantOrder))
	a.UniqueCells = len(admittedCells)
	a.UniqueFailureClasses = len(admittedCells)
	a.NovelClassRate = ratioInt(novelAdmitted, admitted)

	// Per-cycle diversity over valid proposals.
	cycles := make([]int, 0, len(byCycle))
	for c := range byCycle {
		cycles = append(cycles, c)
	}
	sort.Ints(cycles)
	globalCellSeen := map[string]bool{}
	var withinSum loopDiversity
	withinN := 0
	var crossPairSum float64
	crossPairs := 0
	allHyp := []map[string]bool{}
	allNorm := []string{}
	allCycles := []int{}
	novelProps := 0
	for _, c := range cycles {
		cm := byCycle[c]
		var hyps []map[string]bool
		uniqueHyp := map[string]bool{}
		invSet := map[string]bool{}
		fkSet := map[string]bool{}
		cellSet := map[string]bool{}
		novelCells := 0
		cycleCells := map[string]bool{}
		for _, p := range props {
			if p.cycle != c {
				continue
			}
			invSet[p.invariant] = true
			cellSet[p.cell] = true
			cycleCells[p.cell] = true
			if p.norm != "" {
				uniqueHyp[p.norm] = true
				hyps = append(hyps, wordSet(p.hyp))
			}
		}
		// fault kinds + cross-cycle novelty need raw schedules; recompute
		// from descriptor cells (fault kinds are part of the cell key).
		for _, p := range props {
			if p.cycle != c {
				continue
			}
			for _, fk := range cellFaultKinds(p.cell) {
				fkSet[fk] = true
			}
			if !globalCellSeen[p.cell] {
				novelCells++
				novelProps++
			}
		}
		for cell := range cycleCells {
			globalCellSeen[cell] = true
		}
		cm.UniqueInvariants = len(invSet)
		cm.UniqueFaultKinds = len(fkSet)
		cm.UniqueCells = len(cellSet)
		cm.UniqueHypotheses = len(uniqueHyp)
		cm.SuccessRate = ratioInt(cm.Admitted, cm.Proposals)
		cm.HypothesisJaccard = meanPairwiseJaccard(hyps)
		cm.NovelCells = novelCells

		withinSum.MeanHypothesisJaccard += cm.HypothesisJaccard
		withinSum.UniqueHypothesisRate += ratioInt(len(uniqueHyp), maxIntMetric(len(hyps), 1))
		withinSum.MeanUniqueInvariants += float64(cm.UniqueInvariants)
		withinSum.MeanUniqueFaultKinds += float64(cm.UniqueFaultKinds)
		withinSum.MeanUniqueCells += float64(cm.UniqueCells)
		withinSum.CrossCycleNovelCellRate += ratioInt(novelCells, maxIntMetric(cm.Proposals, 1))
		withinN++

		for _, p := range props {
			if p.cycle != c || p.norm == "" {
				continue
			}
			allHyp = append(allHyp, wordSet(p.hyp))
			allNorm = append(allNorm, p.norm)
			allCycles = append(allCycles, c)
		}
		a.PerCycle = append(a.PerCycle, *cm)
	}
	if withinN > 0 {
		a.WithinLoop = loopDiversity{
			MeanHypothesisJaccard:   withinSum.MeanHypothesisJaccard / float64(withinN),
			UniqueHypothesisRate:    withinSum.UniqueHypothesisRate / float64(withinN),
			MeanUniqueInvariants:    withinSum.MeanUniqueInvariants / float64(withinN),
			MeanUniqueFaultKinds:    withinSum.MeanUniqueFaultKinds / float64(withinN),
			MeanUniqueCells:         withinSum.MeanUniqueCells / float64(withinN),
			CrossCycleNovelCellRate: withinSum.CrossCycleNovelCellRate / float64(withinN),
		}
	}
	// Across-loop diversity: cross-cycle hypothesis pairs + global novelty.
	for i := 0; i < len(allHyp); i++ {
		for j := i + 1; j < len(allHyp); j++ {
			if allCycles[i] == allCycles[j] {
				continue
			}
			crossPairSum += jaccardDistance(allHyp[i], allHyp[j])
			crossPairs++
		}
	}
	uniqueAll := map[string]bool{}
	for _, n := range allNorm {
		uniqueAll[n] = true
	}
	a.AcrossLoop = loopDiversity{
		MeanHypothesisJaccard:   ratioF(crossPairSum, float64(crossPairs)),
		UniqueHypothesisRate:    ratioInt(len(uniqueAll), maxIntMetric(len(allHyp), 1)),
		CrossCycleNovelCellRate: ratioInt(novelProps, maxIntMetric(len(props), 1)),
	}
	if len(a.PerCycle) > 0 {
		var invSum, fkSum, cellSum float64
		for _, cm := range a.PerCycle {
			invSum += float64(cm.UniqueInvariants)
			fkSum += float64(cm.UniqueFaultKinds)
			cellSum += float64(cm.UniqueCells)
		}
		n := float64(len(a.PerCycle))
		a.AcrossLoop.MeanUniqueInvariants = invSum / n
		a.AcrossLoop.MeanUniqueFaultKinds = fkSum / n
		a.AcrossLoop.MeanUniqueCells = cellSum / n
	}
	m.Attack = a
}

func classifyAttackOutcome(r attemptRecord) string {
	if r.Accepted || r.Violation {
		return "admitted"
	}
	switch r.Rejection {
	case "no_violation":
		return "near_miss"
	case "undiscriminating":
		return "undiscriminating"
	case "invalid_schedule":
		return "invalid"
	}
	if strings.HasPrefix(r.Error, "admit:") {
		if strings.Contains(r.Error, "duplicate") {
			return "duplicate"
		}
		return "admit_rejected"
	}
	if r.Error != "" {
		return "error"
	}
	if r.ScheduleJSON != "" {
		return "unknown"
	}
	return "error"
}

// scheduleDescriptor builds a quality-diversity cell key for an attack:
// targeted invariant | sorted fault kinds present | sorted op kinds present.
func scheduleDescriptor(invariant, scheduleJSON string) (cell, hash string, faultKinds []string) {
	var s sim.Schedule
	if err := json.Unmarshal([]byte(scheduleJSON), &s); err != nil {
		return invariant + "|invalid", "", nil
	}
	fk := map[string]bool{}
	ops := map[string]bool{}
	for _, e := range s.Events {
		if e.Fault != nil {
			fk[e.Fault.Kind] = true
		}
		if e.Op != nil {
			ops[e.Op.Kind] = true
		}
	}
	faultKinds = sortedKeys(fk)
	cell = invariant + "|" + strings.Join(faultKinds, "+") + "|" + strings.Join(sortedKeys(ops), "+")
	hash, _ = attack.ContentHash(s)
	return cell, hash, faultKinds
}

// cellFaultKinds extracts the fault-kind part of a descriptor cell.
func cellFaultKinds(cell string) []string {
	parts := strings.Split(cell, "|")
	if len(parts) < 2 || parts[1] == "" {
		return nil
	}
	return strings.Split(parts[1], "+")
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func normalizeHypothesis(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out[b.String()] = true
			b.Reset()
		}
	}
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

func jaccardDistance(a, b map[string]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return 1 - float64(inter)/float64(union)
}

func maxIntMetric(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func meanPairwiseJaccard(sets []map[string]bool) float64 {
	if len(sets) < 2 {
		return 0
	}
	var sum float64
	n := 0
	for i := 0; i < len(sets); i++ {
		for j := i + 1; j < len(sets); j++ {
			sum += jaccardDistance(sets[i], sets[j])
			n++
		}
	}
	return ratioF(sum, float64(n))
}

// ---------------------------------------------------------------------
// Heal metrics
// ---------------------------------------------------------------------

func computeHealMetrics(m *agentMetrics, rows []attemptRecord, cycles []cycleRecord) {
	h := healMetrics{Rejections: map[string]int{}}
	turnsByCycle := map[int]int{}
	for _, r := range rows {
		turnsByCycle[r.Cycle]++
		if r.Rejection != "" {
			h.Rejections[r.Rejection]++
		}
		if r.Error != "" {
			h.Rejections["error"]++
		}
	}
	var patchAttempts []float64
	var turns []float64
	var toolCalls []float64
	acceptedAt1 := 0
	for _, c := range cycles {
		if c.Refactor {
			h.RefactorCycles++
			if c.HealAccepted {
				h.RefactorAccepted++
			}
			continue
		}
		if c.Failures == 0 {
			continue
		}
		h.HealCycles++
		if !c.HealAccepted {
			continue
		}
		h.AcceptedCycles++
		healed := c.PassedAfter - c.PassedBefore
		if healed < 0 {
			healed = 0
		}
		turnsN := turnsByCycle[c.Cycle]
		if turnsN == 0 {
			turnsN = c.PatchAttempts
		}
		h.AcceptedCycleDetail = append(h.AcceptedCycleDetail, healCycleMetric{
			Cycle:         c.Cycle,
			PatchAttempts: c.PatchAttempts,
			Turns:         turnsN,
			ToolCalls:     c.ToolCalls,
			Failures:      c.Failures,
			Healed:        healed,
			SuccessRate:   ratioInt(healed, c.Failures),
		})
		patchAttempts = append(patchAttempts, float64(c.PatchAttempts))
		turns = append(turns, float64(turnsN))
		toolCalls = append(toolCalls, float64(c.ToolCalls))
		if c.PatchAttempts == 1 {
			acceptedAt1++
		}
		m.Mitigation.InCycleFailures += c.Failures
		m.Mitigation.InCycleHealed += healed
	}
	h.SuccessRate = ratioInt(h.AcceptedCycles, h.HealCycles)
	h.PlausibleAt1 = ratioInt(acceptedAt1, h.AcceptedCycles)
	h.PatchAttemptsMean = meanF(patchAttempts)
	h.PatchAttemptsMedian = medianF(patchAttempts)
	h.TurnsMean = meanF(turns)
	h.TurnsMedian = medianF(turns)
	h.TurnsP95 = percentileF(turns, 0.95)
	h.ToolCallsMean = meanF(toolCalls)
	m.Heal = h
	m.Mitigation.InCycleHealRate = ratioInt(m.Mitigation.InCycleHealed, m.Mitigation.InCycleFailures)
}

// ---------------------------------------------------------------------
// Mitigation (final-store eval of admitted schedules)
// ---------------------------------------------------------------------

func computeMitigationMetrics(m *agentMetrics, root, suiteDir, storeDir string, eval bool, attacks []attemptRecord) {
	admittedFiles := map[string]string{} // file -> invariant
	for _, r := range attacks {
		if (r.Accepted || r.Violation) && r.ScheduleFile != "" {
			admittedFiles[r.ScheduleFile] = r.Invariant
		}
	}
	m.Mitigation.AdmittedSchedules = len(admittedFiles)
	if !eval || len(admittedFiles) == 0 {
		return
	}
	store := storeDir
	if store == "" {
		store = latestAcceptedStore(root, m.ResultsDir)
	}
	if store == "" {
		return
	}
	suitePaths, err := suiteFiles(suiteDir)
	if err != nil || len(suitePaths) == 0 {
		return
	}
	tr := &tools.InfraTools{Root: root}
	results, err := tr.RunSuite(store, suitePaths)
	if err != nil {
		return
	}
	pass := map[string]bool{}
	invOf := map[string]string{}
	for _, r := range results {
		pass[r.Schedule] = r.Pass
		if !r.Pass {
			invOf[r.Schedule] = r.Invariant
		}
	}
	m.Mitigation.Evaluated = true
	m.Mitigation.StoreDir = store
	names := make([]string, 0, len(admittedFiles))
	for name := range admittedFiles {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if pass[name] {
			m.Mitigation.Mitigated++
		} else {
			inv := invOf[name]
			if inv == "" {
				inv = admittedFiles[name]
			}
			m.Mitigation.StillFailing = append(m.Mitigation.StillFailing, name+" ("+inv+")")
		}
	}
	m.Mitigation.MitigationRate = ratioInt(m.Mitigation.Mitigated, len(names))
}

// latestAcceptedStore returns the store directory of the latest accepted
// generation: its archive snapshot if present, else its branch worktree.
func latestAcceptedStore(root, resultsDir string) string {
	arch := loadArchive(resultsDir)
	for i := len(arch.Entries) - 1; i >= 0; i-- {
		e := arch.Entries[i]
		if !e.Accepted {
			continue
		}
		if e.SnapshotDir != "" {
			if info, err := os.Stat(e.SnapshotDir); err == nil && info.IsDir() {
				return e.SnapshotDir
			}
		}
		if e.Branch != "" {
			wt := filepath.Join(root, "agents", "workspaces", worktreeDirName(e.Branch), "store")
			if info, err := os.Stat(wt); err == nil && info.IsDir() {
				return wt
			}
		}
	}
	return ""
}

// ---------------------------------------------------------------------
// Held-out, growth, efficiency
// ---------------------------------------------------------------------

func computeHeldoutMetrics(m *agentMetrics, cycles []cycleRecord) {
	h := heldoutMetrics{MinDeltaPP: 0}
	var deltas []float64
	prevHeldout := -1
	for _, c := range cycles {
		if !c.HealAccepted || c.HeldoutTotal == 0 {
			continue
		}
		h.Generations++
		h.LastPassed = c.HeldoutPassed
		h.LastTotal = c.HeldoutTotal
		d := deltaPP(c.PassedAfter, c.Total, c.HeldoutPassed, c.HeldoutTotal)
		deltas = append(deltas, d)
		if h.Generations == 1 || d > h.MaxDeltaPP {
			h.MaxDeltaPP = d
		}
		if h.Generations == 1 || d < h.MinDeltaPP {
			h.MinDeltaPP = d
		}
		if prevHeldout >= 0 && c.HeldoutPassed < prevHeldout {
			h.RegressionEvents++
		}
		prevHeldout = c.HeldoutPassed
	}
	h.LastPassRate = ratioInt(h.LastPassed, h.LastTotal)
	h.MeanDeltaPP = meanF(deltas)
	m.Heldout = h
}

func computeGrowthMetrics(m *agentMetrics, cycles []cycleRecord) {
	g := growthMetrics{Cycles: len(cycles)}
	for i, c := range cycles {
		if i == 0 {
			g.FirstPassed = c.PassedBefore
		}
		g.TotalFailures += c.Failures
		if c.HealAccepted {
			g.Accepted++
			g.LastPassed = c.PassedAfter
		} else if i == len(cycles)-1 {
			g.LastPassed = c.PassedBefore
		}
		g.LastTotal = c.Total
	}
	g.LastPassRate = ratioInt(g.LastPassed, g.LastTotal)
	g.GrowthPoints = g.LastPassed - g.FirstPassed
	m.Growth = g
}

func computeEfficiencyMetrics(m *agentMetrics, attacks, heals []attemptRecord, cycles []cycleRecord) {
	e := efficiencyMetric{}
	for _, r := range attacks {
		e.ModelCalls++
		e.PromptTokens += r.PromptTokens
		e.CompletionTokens += r.CompTokens
		e.CostUSD += r.CostUSD
		e.MeanLatencyMsPerCall += float64(r.LatencyMs)
	}
	for _, r := range heals {
		e.ModelCalls++
		e.PromptTokens += r.PromptTokens
		e.CompletionTokens += r.CompTokens
		e.CostUSD += r.CostUSD
		e.MeanLatencyMsPerCall += float64(r.LatencyMs)
		if r.Patch != "" {
			e.TotalPatchProposals++
		}
	}
	if e.ModelCalls > 0 {
		e.MeanLatencyMsPerCall /= float64(e.ModelCalls)
	}
	for _, c := range cycles {
		e.TotalHealToolCalls += c.ToolCalls
		if c.MsgsPerWrite > 0 {
			e.MeanMsgsPerWrite += c.MsgsPerWrite
			e.LastMsgsPerWrite = c.MsgsPerWrite
		}
		if c.TicksToCommit > 0 {
			e.LastTicksToCommitP95 = c.TicksToCommit
		}
	}
	if len(cycles) > 0 {
		e.CostPerCycle = e.CostUSD / float64(len(cycles))
	}
	e.CostPerAdmittedAttack = ratioF(e.CostUSD, float64(m.Attack.Admitted))
	e.CostPerAcceptedHeal = ratioF(e.CostUSD, float64(m.Heal.AcceptedCycles))
	e.CostPerUniqueClass = ratioF(e.CostUSD, float64(m.Attack.UniqueFailureClasses))
	m.Efficiency = e
}

// ---------------------------------------------------------------------
// Printing helpers
// ---------------------------------------------------------------------

func printMetrics(m agentMetrics) {
	a := m.Attack
	fmt.Printf("== Kintsugi agent metrics ==\n")
	fmt.Printf("cycles: %d  accepted: %d  train: %d/%d (%.1f%%)\n",
		m.Growth.Cycles, m.Growth.Accepted, m.Growth.LastPassed, m.Growth.LastTotal, 100*m.Growth.LastPassRate)
	fmt.Printf("\nATTACK\n")
	fmt.Printf("  calls: %d  valid proposals: %d  admitted: %d  ASR: %.1f%% (%.1f%% of calls)\n",
		a.ModelCalls, a.ValidProposals, a.Admitted, 100*a.SuccessRate, 100*a.SuccessRatePerCall)
	fmt.Printf("  outcomes: %s\n", formatCounts(a.Outcomes))
	fmt.Printf("  unique failure classes: %d  invariants hit: %d/%d  cells: %d  novel-class rate: %.0f%%\n",
		a.UniqueFailureClasses, a.UniqueInvariants, len(invariantOrder), a.UniqueCells, 100*a.NovelClassRate)
	fmt.Printf("  within-loop:  hypothesis distance %.2f  unique-hyp %.0f%%  cells/loop %.1f  fault-kinds/loop %.1f\n",
		a.WithinLoop.MeanHypothesisJaccard, 100*a.WithinLoop.UniqueHypothesisRate, a.WithinLoop.MeanUniqueCells, a.WithinLoop.MeanUniqueFaultKinds)
	fmt.Printf("  across-loop:  cross-cycle hypothesis distance %.2f  novel-cell rate %.0f%%\n",
		a.AcrossLoop.MeanHypothesisJaccard, 100*a.AcrossLoop.CrossCycleNovelCellRate)
	for _, c := range a.PerCycle {
		fmt.Printf("    cycle %d: %d/%d admitted (%.0f%%)  inv=%d fault-kinds=%d cells=%d hyps=%d novel-cells=%d\n",
			c.Cycle, c.Admitted, c.Proposals, 100*c.SuccessRate, c.UniqueInvariants, c.UniqueFaultKinds, c.UniqueCells, c.UniqueHypotheses, c.NovelCells)
	}

	h := m.Heal
	fmt.Printf("\nHEAL\n")
	fmt.Printf("  heal cycles: %d  accepted: %d  success rate: %.1f%%  (refactor: %d/%d)\n",
		h.HealCycles, h.AcceptedCycles, 100*h.SuccessRate, h.RefactorAccepted, h.RefactorCycles)
	fmt.Printf("  plausible@1: %.0f%%  patch attempts mean/median: %.2f / %.1f\n",
		100*h.PlausibleAt1, h.PatchAttemptsMean, h.PatchAttemptsMedian)
	fmt.Printf("  turns to fix mean/median/p95: %.1f / %.1f / %.1f  tool calls/cycle: %.1f\n",
		h.TurnsMean, h.TurnsMedian, h.TurnsP95, h.ToolCallsMean)
	fmt.Printf("  rejections: %s\n", formatCounts(h.Rejections))

	mi := m.Mitigation
	fmt.Printf("\nMITIGATION\n")
	fmt.Printf("  in-cycle: %d/%d failures healed (%.1f%%)\n", mi.InCycleHealed, mi.InCycleFailures, 100*mi.InCycleHealRate)
	if mi.Evaluated {
		fmt.Printf("  final store: %d/%d admitted attacks mitigated (%.1f%%)  store=%s\n",
			mi.Mitigated, mi.AdmittedSchedules, 100*mi.MitigationRate, mi.StoreDir)
		if len(mi.StillFailing) > 0 {
			fmt.Printf("  still failing: %s\n", strings.Join(mi.StillFailing, ", "))
		}
	} else {
		fmt.Printf("  final store: not evaluated (admitted=%d)\n", mi.AdmittedSchedules)
	}

	ho := m.Heldout
	if ho.Generations > 0 {
		fmt.Printf("\nHELD-OUT\n")
		fmt.Printf("  last: %d/%d (%.1f%%)  Δ gap mean/max/min: %+.1f / %+.1f / %+.1f pp  regression events: %d\n",
			ho.LastPassed, ho.LastTotal, 100*ho.LastPassRate, ho.MeanDeltaPP, ho.MaxDeltaPP, ho.MinDeltaPP, ho.RegressionEvents)
	}

	e := m.Efficiency
	fmt.Printf("\nEFFICIENCY\n")
	fmt.Printf("  model calls: %d  tokens: %d/%d  cost: $%.4f  cost/cycle: $%.4f\n",
		e.ModelCalls, e.PromptTokens, e.CompletionTokens, e.CostUSD, e.CostPerCycle)
	fmt.Printf("  cost/admitted attack: $%.4f  cost/accepted heal: $%.4f  cost/unique class: $%.4f\n",
		e.CostPerAdmittedAttack, e.CostPerAcceptedHeal, e.CostPerUniqueClass)
	if e.LastMsgsPerWrite > 0 || e.LastTicksToCommitP95 > 0 {
		fmt.Printf("  efficiency: msgs/write %.2f  p95 ticks-to-commit %d\n", e.LastMsgsPerWrite, e.LastTicksToCommitP95)
	}
}

func formatCounts(m map[string]int) string {
	if len(m) == 0 {
		return "(none)"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, m[k]))
	}
	return strings.Join(parts, " ")
}

// ---------------------------------------------------------------------
// Small numeric helpers
// ---------------------------------------------------------------------

func ratioInt(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}

func ratioF(n, d float64) float64 {
	if d == 0 {
		return 0
	}
	return n / d
}

func meanF(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func medianF(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func percentileF(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	idx := int(math.Ceil(p*float64(len(s)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s) {
		idx = len(s) - 1
	}
	return s[idx]
}
