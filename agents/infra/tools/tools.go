package tools

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/quality"
	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/suite"
)

// ScheduleResult is one verdict from the evaluator (agents/infra/eval).
type ScheduleResult struct {
	Schedule      string          `json:"schedule"`
	Seed          int64           `json:"seed"`
	Pass          bool            `json:"pass"`
	Invariant     string          `json:"invariant,omitempty"`
	Op            int             `json:"op,omitempty"`
	TraceLine     int             `json:"traceLine,omitempty"`
	Detail        string          `json:"detail,omitempty"`
	Prefix        []string        `json:"prefix,omitempty"`
	Trace         []string        `json:"trace,omitempty"`
	Truncated     bool            `json:"truncated,omitempty"`
	Atoms         []string        `json:"atoms,omitempty"`
	Metrics       ScheduleMetrics `json:"metrics,omitempty"`
	MinimizedJSON string          `json:"minimizedJson,omitempty"`

	Linearizable          bool   `json:"linearizable"`
	LinearizabilityDetail string `json:"linearizabilityDetail,omitempty"`
}

// ScheduleMetrics are the efficiency measurements for one schedule.
type ScheduleMetrics struct {
	Sends            int     `json:"sends"`
	CommittedWrite   int     `json:"committedWrites"`
	Reads            int     `json:"reads"`
	DurableWrites    int     `json:"durableWrites,omitempty"`
	SlaCommitted     int     `json:"slaCommitted,omitempty"`
	ActiveTicks      int64   `json:"activeTicks,omitempty"`
	MsgsPerWrite     float64 `json:"msgsPerWrite,omitempty"`
	DurableAmp       float64 `json:"durableAmp,omitempty"`
	ReadAmp          float64 `json:"readAmp,omitempty"`
	ThroughputAtSla  float64 `json:"throughputAtSla,omitempty"`
	TicksToCommit    int64   `json:"ticksToCommitP95,omitempty"`
	TicksToCommitP50 int64   `json:"ticksToCommitP50,omitempty"`
	TicksToCommitP99 int64   `json:"ticksToCommitP99,omitempty"`
	TicksToRead      int64   `json:"ticksToReadP95,omitempty"`
	TicksToReadP50   int64   `json:"ticksToReadP50,omitempty"`
	TicksToReadP99   int64   `json:"ticksToReadP99,omitempty"`
	RecoveryTicksP95 int64   `json:"recoveryTicksP95,omitempty"`
	RecoveryTicksMax int64   `json:"recoveryTicksMax,omitempty"`
}

// Outcome is the result of the evaluation cascade for one candidate patch.
type Outcome struct {
	ApplyOK           bool
	CompileOK         bool
	Results           []ScheduleResult
	SuitePassed       int
	SuiteTotal        int
	RejectionReason   string
	Detail            string
	ApplyMs           int64
	BuildMs           int64
	VerifyMs          int64
	ChangedFiles      []string
	BehaviorIdentical bool
	QualityBefore     int
	QualityAfter      int
}

// Tools is the seam between the agent loops and the deterministic
// testbed. InfraTools implements it with temp-copy evaluation against the
// real verifier, validator, and infra admission door.
type Tools interface {
	// RunSuite evaluates the store at storeDir against the given
	// schedule files.
	RunSuite(storeDir string, schedulePaths []string) ([]ScheduleResult, error)

	// Cascade evaluates a candidate patch against a base store directory:
	// apply+build -> failing schedules (stage 2) -> full suite (stage 3).
	Cascade(storeDir string, suitePaths []string, failingPaths []string, patch *Patch) (Outcome, error)

	// CascadeRefactor evaluates a quality-only patch: quality gates,
	// build, then byte-identical full traces on the whole suite plus a
	// strict quality score improvement.
	CascadeRefactor(storeDir string, suitePaths []string, patch *Patch) (Outcome, error)

	// Validate checks a proposed schedule against the contract + bounds,
	// plus dedup against existing suites and per-generation quotas.
	Validate(s sim.Schedule, ctx ValidateContext) error

	// Admit runs the infra admission door on one proposal file:
	// validate, dedup, quota, create-only write to suites/train plus a
	// manifest line.
	Admit(proposalPath string, generation int) (AdmitResult, error)
}

// Efficiency anti-gaming caps (ratchet only tighter).
const (
	MsgsPerWriteCap       = 50
	CommitLatencyCapTicks = 400
)

// ValidateContext carries suite/quota context for schedule validation.
type ValidateContext struct {
	Generation int
	Submitted  int
	Admitted   int
}

// AdmitResult describes an admitted schedule.
type AdmitResult struct {
	Path string
	Hash string
	File string
}

// InfraTools is the Tools implementation: real infra validator,
// verifier, and admission door, with temp-copy evaluation using
// agents/infra/eval.
type InfraTools struct {
	// Root is the harness repo root (source of go.mod, sim/,
	// tools/verify, tools/attack, agents/infra/eval). The store under test is
	// copied from the caller-supplied storeDir (a cycle worktree's store/).
	Root string

	// baseTraces caches full-trace base results for refactor cascades,
	// keyed by store dir + suite shape. Only used serially by heal.
	baseTraces map[string][]ScheduleResult
	baseOrder  []string
}

// RunSuite evaluates the store at storeDir against schedulePaths.
func (t *InfraTools) RunSuite(storeDir string, schedulePaths []string) ([]ScheduleResult, error) {
	tmp, err := t.prepareTempCopy(storeDir, nil)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	return evalIn(tmp, schedulePaths)
}

// Cascade runs the cheap-to-expensive evaluation cascade for one patch.
func (t *InfraTools) Cascade(storeDir string, suitePaths []string, failingPaths []string, patch *Patch) (Outcome, error) {
	var out Outcome
	out.SuiteTotal = len(suitePaths)

	applyStart := time.Now()
	tmp, err := t.prepareTempCopy(storeDir, patch)
	if err != nil {
		out.ApplyOK = false
		out.RejectionReason = "patch_apply"
		out.Detail = err.Error()
		out.ApplyMs = time.Since(applyStart).Milliseconds()
		return out, nil
	}
	defer os.RemoveAll(tmp)
	out.ApplyOK = true
	out.ApplyMs = time.Since(applyStart).Milliseconds()
	if patch != nil {
		out.ChangedFiles = patch.ChangedFiles()
	}

	// Quality gates on the changed files (before compile).
	if patch != nil {
		if issues := quality.CheckStore(filepath.Join(tmp, "store"), patch.ChangedFiles()); len(issues) > 0 {
			out.ApplyOK = true
			out.RejectionReason = "quality_gate"
			out.Detail = truncate(strings.Join(issues, "; "), 800)
			return out, nil
		}
	}

	// Stage 1: compile + vet.
	buildStart := time.Now()
	stderr, err := buildIn(tmp)
	out.BuildMs = time.Since(buildStart).Milliseconds()
	if err != nil {
		out.CompileOK = false
		out.RejectionReason = "compile_error"
		out.Detail = truncate(strings.TrimSpace(stderr), 800)
		return out, nil
	}
	out.CompileOK = true

	// Stage 2: at least one failing schedule must now pass (strict
	// improvement pre-check). Partial fixes are allowed.
	verifyStart := time.Now()
	if len(failingPaths) > 0 {
		failingResults, err := evalInOpts(tmp, failingPaths, false, false)
		if err != nil {
			return out, err
		}
		improved := 0
		for _, r := range failingResults {
			if r.Pass {
				improved++
			}
		}
		if improved == 0 {
			out.VerifyMs = time.Since(verifyStart).Milliseconds()
			out.RejectionReason = "no_improvement"
			out.Detail = fmt.Sprintf("none of the %d failing schedules now pass", len(failingPaths))
			return out, nil
		}
	}

	// Stage 3: full suite.
	results, err := evalInOpts(tmp, suitePaths, false, false)
	if err != nil {
		return out, err
	}
	out.VerifyMs = time.Since(verifyStart).Milliseconds()
	out.Results = results
	for _, r := range results {
		if r.Pass {
			out.SuitePassed++
		}
	}
	// Efficiency anti-gaming gates (limits.go caps).
	var sends, committed int
	for _, r := range results {
		sends += r.Metrics.Sends
		committed += r.Metrics.CommittedWrite
		if r.Metrics.TicksToCommit > CommitLatencyCapTicks {
			out.RejectionReason = "commit_latency"
			out.Detail = fmt.Sprintf("schedule %s: p95 ticks-to-commit %d > cap %d",
				r.Schedule, r.Metrics.TicksToCommit, CommitLatencyCapTicks)
			return out, nil
		}
	}
	if committed > 0 && sends > MsgsPerWriteCap*committed {
		out.RejectionReason = "message_flood"
		out.Detail = fmt.Sprintf("suite sends %d for %d committed writes (%.1f msgs/write > cap %d)",
			sends, committed, float64(sends)/float64(committed), MsgsPerWriteCap)
		return out, nil
	}
	return out, nil
}

// CascadeRefactor evaluates a quality-only patch: apply, quality gates,
// build+vet, then require byte-identical full traces on the whole suite
// (behavior preserved) and a strict quality score improvement.
func (t *InfraTools) CascadeRefactor(storeDir string, suitePaths []string, patch *Patch) (Outcome, error) {
	var out Outcome
	out.SuiteTotal = len(suitePaths)

	tmp, err := t.prepareTempCopy(storeDir, patch)
	if err != nil {
		out.RejectionReason = "patch_apply"
		out.Detail = err.Error()
		return out, nil
	}
	defer os.RemoveAll(tmp)
	out.ApplyOK = true
	if patch != nil {
		out.ChangedFiles = patch.ChangedFiles()
	}
	if patch != nil {
		if issues := quality.CheckStore(filepath.Join(tmp, "store"), patch.ChangedFiles()); len(issues) > 0 {
			out.RejectionReason = "quality_gate"
			out.Detail = truncate(strings.Join(issues, "; "), 800)
			return out, nil
		}
	}
	stderr, err := buildIn(tmp)
	if err != nil {
		out.RejectionReason = "compile_error"
		out.Detail = truncate(strings.TrimSpace(stderr), 800)
		return out, nil
	}
	out.CompileOK = true

	out.QualityBefore = quality.Score(storeDir)
	out.QualityAfter = quality.Score(filepath.Join(tmp, "store"))

	// Base traces (cached per store directory + suite shape; the base
	// does not depend on the patch).
	baseResults, err := t.refactorBaseTraces(storeDir, suitePaths)
	if err != nil {
		return out, err
	}
	patchedResults, err := evalInOpts(tmp, suitePaths, true, false)
	if err != nil {
		return out, err
	}
	out.Results = patchedResults
	for _, r := range patchedResults {
		if r.Pass {
			out.SuitePassed++
		}
	}
	if len(baseResults) != len(patchedResults) {
		out.RejectionReason = "behavior_changed"
		out.Detail = "result count differs"
		return out, nil
	}
	for i := range baseResults {
		a, b := baseResults[i], patchedResults[i]
		if a.Schedule != b.Schedule || a.Pass != b.Pass || len(a.Trace) != len(b.Trace) {
			out.RejectionReason = "behavior_changed"
			out.Detail = fmt.Sprintf("schedule %s: trace/pass differs", a.Schedule)
			return out, nil
		}
		for j := range a.Trace {
			if a.Trace[j] != b.Trace[j] {
				out.RejectionReason = "behavior_changed"
				out.Detail = fmt.Sprintf("schedule %s: trace line %d differs", a.Schedule, j+1)
				return out, nil
			}
		}
	}
	out.BehaviorIdentical = true
	if out.QualityAfter >= out.QualityBefore {
		out.RejectionReason = "quality_no_gain"
		out.Detail = fmt.Sprintf("quality score %d -> %d (no improvement)", out.QualityBefore, out.QualityAfter)
		return out, nil
	}
	return out, nil
}

// Validate checks a proposed schedule with infra's real validator
// (tools/attack, bounds-driven), including dedup against existing
// suites and per-generation quota checks when a generation is given.
func (t *InfraTools) Validate(s sim.Schedule, ctx ValidateContext) error {
	opts := attack.ValidateOptions{
		Generation:     ctx.Generation,
		Submitted:      ctx.Submitted,
		Admitted:       ctx.Admitted,
		ExistingHashes: t.existingHashes(),
	}
	if ctx.Generation > 0 {
		opts.SuiteSize = t.suiteSize()
	}
	d := attack.ValidateWithOptions(s, opts)
	if d.Valid {
		return nil
	}
	return formatDecision(d)
}

// Admit runs the infra admission door on one proposal file. The proposal
// is an envelope {"schedule": ..., provenance...}; Admit validates,
// dedups against the train and held-out suites plus the manifest, applies
// the per-generation quota, writes the schedule to
// suites/train/<content-hash>.json (create-only), and appends a manifest
// line with provenance.
func (t *InfraTools) Admit(proposalPath string, generation int) (AdmitResult, error) {
	if generation <= 0 {
		return AdmitResult{}, fmt.Errorf("generation must be > 0")
	}
	data, err := os.ReadFile(proposalPath)
	if err != nil {
		return AdmitResult{}, err
	}
	scheduleRaw, provenance, err := suite.ParseProposal(data)
	if err != nil {
		return AdmitResult{}, fmt.Errorf("%s: %w", proposalPath, err)
	}
	if prov, ok := provenance.(map[string]any); ok {
		if target, _ := prov["targeted_invariant"].(string); target == "liveness-floor" {
			return AdmitResult{}, fmt.Errorf("%s: liveness-floor is system-checked, not an attack target", proposalPath)
		}
	}
	s, err := sim.ParseSchedule(scheduleRaw)
	if err != nil {
		return AdmitResult{}, fmt.Errorf("%s: %w", proposalPath, err)
	}
	if d := attack.ValidateWithOptions(s, attack.ValidateOptions{}); !d.Valid {
		return AdmitResult{}, formatDecision(d)
	}
	hash, err := attack.ContentHash(s)
	if err != nil {
		return AdmitResult{}, err
	}
	root := t.Root
	if root == "" {
		root = "."
	}
	manifestPath := suite.ManifestPath(root)
	manifest, err := suite.LoadManifest(manifestPath)
	if err != nil {
		return AdmitResult{}, err
	}
	existing := t.existingHashes()
	for _, e := range manifest {
		if e.Hash != "" {
			existing[e.Hash] = true
		}
	}
	if existing[hash] {
		return AdmitResult{}, fmt.Errorf("duplicate schedule %s", hash)
	}
	priorAdmitted := 0
	for _, e := range manifest {
		if e.Generation == generation {
			priorAdmitted++
		}
	}
	if fail := attack.CheckQuota(attack.QuotaUsage{
		Submitted: priorAdmitted,
		Admitted:  priorAdmitted,
		SuiteSize: t.suiteSize(),
	}); fail != nil {
		return AdmitResult{}, fmt.Errorf("%s: %s", fail.Code, fail.Detail)
	}

	trainDir := filepath.Join(root, "suites", "train")
	if err := os.MkdirAll(trainDir, 0o755); err != nil {
		return AdmitResult{}, err
	}
	name := hash + ".json"
	path := filepath.Join(trainDir, name)
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return AdmitResult{}, err
	}
	raw = append(raw, '\n')
	if err := writeCreateOnly(path, raw); err != nil {
		return AdmitResult{}, err
	}
	if err := suite.AppendManifest(manifestPath, suite.ManifestEntry{
		Hash:       hash,
		Generation: generation,
		Provenance: provenance,
	}); err != nil {
		return AdmitResult{}, err
	}
	return AdmitResult{Path: path, Hash: hash, File: name}, nil
}

func writeCreateOnly(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("refusing to overwrite existing file %s", path)
		}
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func formatDecision(d attack.Decision) error {
	var parts []string
	for _, issue := range d.Issues {
		if issue.Event != nil {
			parts = append(parts, fmt.Sprintf("event %d: %s: %s", *issue.Event, issue.Code, issue.Detail))
		} else {
			parts = append(parts, fmt.Sprintf("%s: %s", issue.Code, issue.Detail))
		}
	}
	if len(parts) == 0 {
		return fmt.Errorf("invalid schedule: %v", d.Codes)
	}
	return fmt.Errorf("invalid schedule: %s", strings.Join(parts, "; "))
}

// existingHashes collects content hashes of every schedule in the known
// suite directories under the harness root.
func (t *InfraTools) existingHashes() map[string]bool {
	out := map[string]bool{}
	if t.Root == "" {
		return out
	}
	for _, dir := range []string{
		filepath.Join(t.Root, "suites", "train"),
		filepath.Join(t.Root, "suites", "heldout"),
	} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			sched, err := sim.LoadSchedule(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			if h, err := attack.ContentHash(sched); err == nil {
				out[h] = true
			}
		}
	}
	return out
}

func (t *InfraTools) suiteSize() int {
	if t.Root == "" {
		return 0
	}
	entries, err := os.ReadDir(filepath.Join(t.Root, "suites", "train"))
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			n++
		}
	}
	return n
}

// prepareTempCopy copies the harness's sim/tools/verify/tools/attack/
// agents/infra/eval/go.mod plus the given store directory into a temp module
// and optionally applies a patch to store/.
func (t *InfraTools) prepareTempCopy(storeDir string, patch *Patch) (string, error) {
	tmp, err := os.MkdirTemp("", "kintsugi-eval-")
	if err != nil {
		return "", err
	}
	cleanup := func(err error) (string, error) {
		os.RemoveAll(tmp)
		return "", err
	}

	if err := copyFile(filepath.Join(t.Root, "go.mod"), filepath.Join(tmp, "go.mod")); err != nil {
		return cleanup(err)
	}
	if _, err := os.Stat(filepath.Join(t.Root, "go.sum")); err == nil {
		if err := copyFile(filepath.Join(t.Root, "go.sum"), filepath.Join(tmp, "go.sum")); err != nil {
			return cleanup(err)
		}
	}
	for _, dir := range []string{"sim", "tools/verify", "tools/attack", "agents/infra/fingerprint", "agents/infra/quality", "agents/infra/eval"} {
		if err := copyTree(filepath.Join(t.Root, filepath.FromSlash(dir)), filepath.Join(tmp, filepath.FromSlash(dir))); err != nil {
			return cleanup(err)
		}
	}
	if err := copyTree(storeDir, filepath.Join(tmp, "store")); err != nil {
		return cleanup(err)
	}
	if patch != nil {
		if _, err := patch.ApplyToDir(tmp); err != nil {
			return cleanup(err)
		}
	}
	return tmp, nil
}

func buildIn(dir string) (string, error) {
	var buf bytes.Buffer
	for _, args := range [][]string{{"build", "./store"}, {"vet", "./store"}} {
		cmd := exec.Command(findGo(), args...)
		cmd.Dir = dir
		cmd.Stdout = &buf
		cmd.Stderr = &buf
		if err := cmd.Run(); err != nil {
			return buf.String(), err
		}
	}
	return buf.String(), nil
}

func evalIn(dir string, schedulePaths []string) ([]ScheduleResult, error) {
	return evalInOpts(dir, schedulePaths, false, true)
}

func evalInOpts(dir string, schedulePaths []string, fullTrace, minimize bool) ([]ScheduleResult, error) {
	args := []string{"run", "./agents/infra/eval", "-schedules", strings.Join(schedulePaths, ",")}
	if fullTrace {
		args = append(args, "-max-trace", "1000000")
	}
	if !minimize {
		args = append(args, "-minimize=false")
	}
	cmd := exec.Command(findGo(), args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("eval failed: %v: %s", err, truncate(stderr.String(), 800))
	}

	var out []ScheduleResult
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r ScheduleResult
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("eval output: %w (%s)", err, truncate(line, 200))
		}
		out = append(out, r)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func findGo() string {
	if path, err := exec.LookPath("go"); err == nil {
		return path
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidate := filepath.Join(home, ".local", "toolchain", "go", "bin", "go")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "go"
}

func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(src, dst)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// refactorBaseTraces returns the full-trace suite results for the base
// store, computing them once per store directory and suite shape.
func (t *InfraTools) refactorBaseTraces(storeDir string, suitePaths []string) ([]ScheduleResult, error) {
	key := storeDir + "|" + strings.Join(baseNamesOf(suitePaths), ",")
	if t.baseTraces == nil {
		t.baseTraces = map[string][]ScheduleResult{}
	}
	if cached, ok := t.baseTraces[key]; ok {
		return cached, nil
	}
	baseTmp, err := t.prepareTempCopy(storeDir, nil)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(baseTmp)
	results, err := evalInOpts(baseTmp, suitePaths, true, false)
	if err != nil {
		return nil, err
	}
	t.baseTraces[key] = results
	t.baseOrder = append(t.baseOrder, key)
	const maxCached = 4
	for len(t.baseOrder) > maxCached {
		delete(t.baseTraces, t.baseOrder[0])
		t.baseOrder = t.baseOrder[1:]
	}
	return results, nil
}

func baseNamesOf(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		out = append(out, filepath.Base(p))
	}
	return out
}
