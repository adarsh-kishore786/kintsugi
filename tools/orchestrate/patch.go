package orchestrate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

// PatchOptions configures one orchestrate patch evaluation.
type PatchOptions struct {
	Root     string
	DiffPath string
	Suite    string
}

// ScheduleOutcome is one candidate verdict on one suite schedule.
type ScheduleOutcome struct {
	Schedule    string `json:"schedule"`
	Pass        bool   `json:"pass"`
	Invariant   string `json:"invariant,omitempty"`
	Op          int    `json:"op,omitempty"`
	TraceLine   int    `json:"trace_line,omitempty"`
	Detail      string `json:"detail,omitempty"`
	Truncated   bool   `json:"truncated"`
	PrefixShape string `json:"prefix_shape,omitempty"`
}

// PatchResult is the scored candidate record. It never merges.
type PatchResult struct {
	DiffHash        string            `json:"diff_hash"`
	Suite           string            `json:"suite"`
	ApplyOK         bool              `json:"apply_ok"`
	CompileOK       bool              `json:"compile_ok"`
	StubRejected    bool              `json:"stub_rejected,omitempty"`
	ChangedFiles    []string          `json:"changed_files,omitempty"`
	BaselinePassed  int               `json:"baseline_passed"`
	Passed          int               `json:"passed"`
	Total           int               `json:"total"`
	Regressions     []string          `json:"regressions"`
	Improved        []string          `json:"improved"`
	PerVerdict      map[string]int    `json:"per_verdict"`
	Results         []ScheduleOutcome `json:"results"`
	RejectionReason string            `json:"rejection_reason,omitempty"`
	Detail          string            `json:"detail,omitempty"`
}

// OK reports whether the candidate applied, compiled, was not a stub, and
// tripped no regression gate.
func (r PatchResult) OK() bool {
	return r.ApplyOK && r.CompileOK && !r.StubRejected && len(r.Regressions) == 0 && r.RejectionReason == ""
}

type patchEdit struct {
	file    string
	full    bool
	search  string
	replace string
}

type parsedPatch struct {
	raw     string
	hash    string
	format  string // blocks | unified
	edits   []patchEdit
	unified []byte
	files   []string
	p0      bool
}

func parsePatchFile(path string) (*parsedPatch, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parsePatch(string(raw))
}

func parsePatch(text string) (*parsedPatch, error) {
	raw := text
	text = strings.ReplaceAll(text, "\r\n", "\n")
	sum := sha256.Sum256([]byte(normalizePatchText(raw)))
	p := &parsedPatch{raw: raw, hash: hex.EncodeToString(sum[:])[:8]}

	if strings.Contains(text, "<<<<<<< SEARCH") || strings.Contains(text, "<<<<<<< FULL") {
		p.format = "blocks"
		edits, files, err := parseBlockPatch(text)
		if err != nil {
			return nil, err
		}
		p.edits = edits
		p.files = files
		return p, nil
	}

	p.format = "unified"
	files, p0, err := validateUnifiedDiff(text)
	if err != nil {
		return nil, err
	}
	p.files = files
	p.p0 = p0
	p.unified = []byte(text)
	return p, nil
}

func normalizePatchText(s string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "```") {
			continue
		}
		b.WriteString(t)
		b.WriteByte('\n')
	}
	return b.String()
}

func parseBlockPatch(text string) ([]patchEdit, []string, error) {
	lines := strings.Split(text, "\n")
	var edits []patchEdit
	currentFile := ""
	i := 0
	for i < len(lines) {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "```") {
			i++
			continue
		}
		if rest, ok := fileMarker(line); ok {
			currentFile = rest
			i++
			continue
		}
		switch line {
		case "<<<<<<< SEARCH":
			if currentFile == "" {
				return nil, nil, fmt.Errorf("patch: SEARCH block before any FILE: marker (line %d)", i+1)
			}
			searchStart := i + 1
			j := searchStart
			for j < len(lines) && strings.TrimSpace(lines[j]) != "=======" {
				j++
			}
			if j >= len(lines) {
				return nil, nil, fmt.Errorf("patch: unterminated SEARCH block (line %d)", i+1)
			}
			sep := j
			k := sep + 1
			for k < len(lines) && strings.TrimSpace(lines[k]) != ">>>>>>> REPLACE" {
				k++
			}
			if k >= len(lines) {
				return nil, nil, fmt.Errorf("patch: unterminated REPLACE block (line %d)", i+1)
			}
			edits = append(edits, patchEdit{
				file:    currentFile,
				search:  strings.Join(lines[searchStart:sep], "\n"),
				replace: strings.Join(lines[sep+1:k], "\n"),
			})
			i = k + 1
		case "<<<<<<< FULL":
			if currentFile == "" {
				return nil, nil, fmt.Errorf("patch: FULL block before any FILE: marker (line %d)", i+1)
			}
			start := i + 1
			j := start
			for j < len(lines) && strings.TrimSpace(lines[j]) != ">>>>>>> END" {
				j++
			}
			if j >= len(lines) {
				return nil, nil, fmt.Errorf("patch: unterminated FULL block (line %d)", i+1)
			}
			edits = append(edits, patchEdit{
				file:    currentFile,
				full:    true,
				replace: strings.Join(lines[start:j], "\n"),
			})
			i = j + 1
		default:
			i++
		}
	}
	if len(edits) == 0 {
		return nil, nil, fmt.Errorf("patch: no edit blocks found")
	}
	seen := map[string]bool{}
	var files []string
	for _, e := range edits {
		if err := validateStorePath(e.file); err != nil {
			return nil, nil, err
		}
		if !seen[e.file] {
			seen[e.file] = true
			files = append(files, e.file)
		}
	}
	sort.Strings(files)
	return edits, files, nil
}

func fileMarker(line string) (string, bool) {
	l := strings.TrimSpace(line)
	l = strings.TrimPrefix(l, "**")
	l = strings.TrimSuffix(l, "**")
	upper := strings.ToUpper(l)
	for _, prefix := range []string{"FILE:", "FILE :"} {
		if strings.HasPrefix(upper, prefix) {
			rest := strings.TrimSpace(l[len(prefix):])
			rest = strings.Trim(rest, "`\"'")
			if rest != "" {
				return rest, true
			}
		}
	}
	return "", false
}

func validateUnifiedDiff(text string) ([]string, bool, error) {
	seen := map[string]bool{}
	hasPrefix := false
	hasHeader := false
	addPath := func(raw string) error {
		raw = strings.TrimSpace(raw)
		if i := strings.IndexByte(raw, '\t'); i >= 0 {
			raw = raw[:i]
		}
		raw = strings.Trim(raw, "\"")
		if raw == "" || raw == "/dev/null" {
			return nil
		}
		if strings.HasPrefix(raw, "a/") || strings.HasPrefix(raw, "b/") {
			hasPrefix = true
			raw = raw[2:]
		}
		if err := validateStorePath(raw); err != nil {
			return err
		}
		if !seen[raw] {
			seen[raw] = true
		}
		return nil
	}
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			hasHeader = true
			rest := strings.TrimPrefix(line, "diff --git ")
			fields := strings.Fields(rest)
			if len(fields) >= 2 {
				if err := addPath(fields[0]); err != nil {
					return nil, false, err
				}
				if err := addPath(fields[1]); err != nil {
					return nil, false, err
				}
			}
		case strings.HasPrefix(line, "--- "):
			hasHeader = true
			if err := addPath(strings.TrimPrefix(line, "--- ")); err != nil {
				return nil, false, err
			}
		case strings.HasPrefix(line, "+++ "):
			hasHeader = true
			if err := addPath(strings.TrimPrefix(line, "+++ ")); err != nil {
				return nil, false, err
			}
		case strings.HasPrefix(line, "rename from "), strings.HasPrefix(line, "rename to "),
			strings.HasPrefix(line, "copy from "), strings.HasPrefix(line, "copy to "):
			idx := strings.IndexByte(line, ' ')
			if err := addPath(strings.TrimSpace(line[idx+1:])); err != nil {
				return nil, false, err
			}
		}
	}
	if !hasHeader {
		return nil, false, fmt.Errorf("patch: not a unified diff or edit-block patch")
	}
	files := make([]string, 0, len(seen))
	for f := range seen {
		files = append(files, f)
	}
	sort.Strings(files)
	return files, !hasPrefix, nil
}

func validateStorePath(p string) error {
	clean := filepath.ToSlash(filepath.Clean(p))
	if !strings.HasPrefix(clean, "store/") {
		return fmt.Errorf("patch: path %q is outside store/ (agent write scope)", p)
	}
	if strings.Contains(clean, "..") {
		return fmt.Errorf("patch: path %q escapes store/", p)
	}
	return nil
}

func (p *parsedPatch) applyTo(root string) ([]string, error) {
	if p.format == "unified" {
		args := []string{"apply", "--whitespace=nowarn"}
		if p.p0 {
			args = append(args, "-p0")
		} else {
			args = append(args, "-p1")
		}
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Stdin = bytes.NewReader(p.unified)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("git apply: %v: %s", err, strings.TrimSpace(string(out)))
		}
		return append([]string(nil), p.files...), nil
	}

	changed := map[string]bool{}
	for _, e := range p.edits {
		path := filepath.Join(root, filepath.FromSlash(e.file))
		if e.full {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return nil, err
			}
			content := e.replace
			if !strings.HasSuffix(content, "\n") {
				content += "\n"
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				return nil, err
			}
			changed[e.file] = true
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.file, err)
		}
		orig := strings.ReplaceAll(string(raw), "\r\n", "\n")
		updated, ok := replaceOnce(orig, e.search, e.replace)
		if !ok {
			return nil, fmt.Errorf("SEARCH block not found in %s", e.file)
		}
		if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
			return nil, err
		}
		changed[e.file] = true
	}
	files := make([]string, 0, len(changed))
	for f := range changed {
		files = append(files, f)
	}
	sort.Strings(files)
	return files, nil
}

func replaceOnce(text, search, replace string) (string, bool) {
	if strings.Contains(text, search) {
		return strings.Replace(text, search, replace, 1), true
	}
	textLines := strings.Split(text, "\n")
	searchLines := strings.Split(search, "\n")
	if len(searchLines) == 0 {
		return text, false
	}
	for i := 0; i+len(searchLines) <= len(textLines); i++ {
		match := true
		for j := range searchLines {
			if strings.TrimRight(textLines[i+j], " \t") != strings.TrimRight(searchLines[j], " \t") {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		repLines := strings.Split(replace, "\n")
		out := append([]string{}, textLines[:i]...)
		out = append(out, repLines...)
		out = append(out, textLines[i+len(searchLines):]...)
		return strings.Join(out, "\n"), true
	}
	return text, false
}

type suiteSchedule struct {
	name string
	path string
	s    sim.Schedule
}

func loadSuite(root, suite string) (string, []suiteSchedule, error) {
	dir, err := suiteDir(root, suite)
	if err != nil {
		return "", nil, err
	}
	paths, err := scheduleFiles(dir)
	if err != nil {
		return "", nil, err
	}
	out := make([]suiteSchedule, 0, len(paths))
	for _, path := range paths {
		s, err := sim.LoadSchedule(path)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", path, err)
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", nil, err
		}
		out = append(out, suiteSchedule{name: filepath.Base(path), path: abs, s: s})
	}
	return dir, out, nil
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

func createWorktree(root string) (string, func(), error) {
	tmp, err := os.MkdirTemp("", "kintsugi-patch-")
	if err != nil {
		return "", nil, err
	}
	wt := filepath.Join(tmp, "wt")
	worktreeMu.Lock()
	cmd := exec.Command("git", "-C", root, "worktree", "add", "--detach", wt, "HEAD")
	out, err := cmd.CombinedOutput()
	worktreeMu.Unlock()
	if err == nil {
		// The worktree starts at HEAD; overlay the current store/ working
		// tree so uncommitted evolved store code is the patch base.
		if err := overlayDir(filepath.Join(root, "store"), filepath.Join(wt, "store")); err != nil {
			worktreeMu.Lock()
			_ = exec.Command("git", "-C", root, "worktree", "remove", "--force", wt).Run()
			worktreeMu.Unlock()
			_ = os.RemoveAll(tmp)
			return "", nil, err
		}
		cleanup := func() {
			worktreeMu.Lock()
			_ = exec.Command("git", "-C", root, "worktree", "remove", "--force", wt).Run()
			worktreeMu.Unlock()
			_ = os.RemoveAll(tmp)
		}
		return wt, cleanup, nil
	}
	// Fallback for non-git checkouts: copy the tree into a temp workspace.
	if err := copyTreeFiltered(root, wt); err != nil {
		_ = os.RemoveAll(tmp)
		return "", nil, fmt.Errorf("create worktree: git: %v: %s; copy: %v", err, strings.TrimSpace(string(out)), err)
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	return wt, cleanup, nil
}

// overlayDir copies src over dst, replacing files but keeping dst's
// existing files not present in src (for example generated artifacts).
func overlayDir(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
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
		if err := overlayDir(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyTreeFiltered(src, dst string) error {
	skip := map[string]bool{
		".git": true, "runs": true, "bin": true, "kintsugi": true,
		"node_modules": true, "dist": true,
	}
	var walk func(string, string) error
	walk = func(s, d string) error {
		info, err := os.Stat(s)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return copyFile(s, d)
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		entries, err := os.ReadDir(s)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if skip[e.Name()] {
				continue
			}
			rel, _ := filepath.Rel(src, filepath.Join(s, e.Name()))
			slash := filepath.ToSlash(rel)
			if strings.HasPrefix(slash, "agents/results") || strings.HasPrefix(slash, "agents/workspaces") ||
				strings.HasPrefix(slash, "web/node_modules") {
				continue
			}
			if err := walk(filepath.Join(s, e.Name()), filepath.Join(d, e.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(src, dst)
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

func buildBinary(goBin, dir, outPath string) (string, error) {
	cmd := exec.Command(goBin, "build", "-o", outPath, ".")
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return strings.TrimSpace(buf.String()), err
}

func runSuiteWithBinary(bin, dir string, schedules []suiteSchedule) ([]ScheduleOutcome, error) {
	traceDir, err := os.MkdirTemp("", "kintsugi-traces-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(traceDir)

	out := make([]ScheduleOutcome, 0, len(schedules))
	for i, sc := range schedules {
		tracePath := filepath.Join(traceDir, fmt.Sprintf("%03d.jsonl", i))
		cmd := exec.Command(bin, "verify", "run", "--schedule", sc.path, "--out", tracePath, "--json")
		cmd.Dir = dir
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("verify run %s: %v: %s", sc.name, err, strings.TrimSpace(stderr.String()))
		}
		var raw struct {
			Pass      bool   `json:"pass"`
			Invariant string `json:"invariant"`
			Op        int    `json:"op"`
			TraceLine int    `json:"trace_line"`
			Detail    string `json:"detail"`
			Truncated bool   `json:"truncated"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
			return nil, fmt.Errorf("verify run %s output: %w", sc.name, err)
		}
		outcome := ScheduleOutcome{
			Schedule:  sc.name,
			Pass:      raw.Pass,
			Invariant: raw.Invariant,
			Op:        raw.Op,
			TraceLine: raw.TraceLine,
			Detail:    raw.Detail,
			Truncated: raw.Truncated,
		}
		if !raw.Pass {
			if trace, err := verify.LoadTrace(tracePath); err == nil {
				line := raw.TraceLine
				if line <= 0 || line > len(trace) {
					line = len(trace)
				}
				outcome.PrefixShape = prefixShape(trace, line)
			}
		}
		out = append(out, outcome)
	}
	return out, nil
}

func isStubStore(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "store", "api.go"))
	if err != nil {
		return false
	}
	api := string(raw)
	return strings.Contains(api, "Put(key, value string) bool { return false }") ||
		strings.Contains(api, "Put(key, value string) bool {\n\treturn false\n}")
}

// EvaluatePatch scores one candidate patch end to end in a fresh
// worktree, appends the result record, and never merges.
func EvaluatePatch(opts PatchOptions) (PatchResult, error) {
	if opts.Root == "" {
		opts.Root = "."
	}
	raw, err := os.ReadFile(opts.DiffPath)
	if err != nil {
		return PatchResult{}, err
	}
	p, parseErr := parsePatch(string(raw))
	if parseErr != nil {
		res := PatchResult{
			DiffHash:        hashRawPatch(string(raw)),
			Suite:           opts.Suite,
			Regressions:     []string{},
			Improved:        []string{},
			PerVerdict:      map[string]int{},
			Results:         []ScheduleOutcome{},
			RejectionReason: "patch_parse",
			Detail:          parseErr.Error(),
		}
		_ = appendPatchRecord(opts.Root, res)
		return res, nil
	}

	_, schedules, err := loadSuite(opts.Root, opts.Suite)
	if err != nil {
		return PatchResult{}, err
	}

	wt, cleanup, err := createWorktree(opts.Root)
	if err != nil {
		return PatchResult{}, err
	}
	defer cleanup()
	tmpBase := filepath.Dir(wt)
	goBin := findGo()

	res := PatchResult{
		DiffHash:    p.hash,
		Suite:       opts.Suite,
		Total:       len(schedules),
		Regressions: []string{},
		Improved:    []string{},
		PerVerdict:  map[string]int{},
		Results:     []ScheduleOutcome{},
	}

	baselineBin := filepath.Join(tmpBase, "kintsugi-baseline")
	if buildOut, err := buildBinary(goBin, wt, baselineBin); err != nil {
		return PatchResult{}, fmt.Errorf("baseline build failed: %s", truncate(buildOut, 800))
	}
	baseline, err := runSuiteWithBinary(baselineBin, wt, schedules)
	if err != nil {
		return PatchResult{}, err
	}
	baselinePass := make(map[string]bool, len(baseline))
	for _, r := range baseline {
		baselinePass[r.Schedule] = r.Pass
		if r.Pass {
			res.BaselinePassed++
		}
	}

	files, applyErr := p.applyTo(wt)
	if applyErr != nil {
		res.ApplyOK = false
		res.RejectionReason = "patch_apply"
		res.Detail = applyErr.Error()
		_ = appendPatchRecord(opts.Root, res)
		return res, nil
	}
	res.ApplyOK = true
	res.ChangedFiles = files

	if isStubStore(wt) {
		res.StubRejected = true
		res.RejectionReason = "stub_store"
		res.Detail = "candidate leaves the store at the stub floor"
		_ = appendPatchRecord(opts.Root, res)
		return res, nil
	}

	candidateBin := filepath.Join(tmpBase, "kintsugi-candidate")
	if buildOut, err := buildBinary(goBin, wt, candidateBin); err != nil {
		res.CompileOK = false
		res.RejectionReason = "compile_error"
		res.Detail = truncate(buildOut, 800)
		_ = appendPatchRecord(opts.Root, res)
		return res, nil
	}
	res.CompileOK = true

	results, err := runSuiteWithBinary(candidateBin, wt, schedules)
	if err != nil {
		return PatchResult{}, err
	}
	res.Results = results
	for _, r := range results {
		if r.Pass {
			res.Passed++
			res.PerVerdict["pass"]++
		} else {
			inv := r.Invariant
			if inv == "" {
				inv = "unknown"
			}
			res.PerVerdict[inv]++
		}
		base, ok := baselinePass[r.Schedule]
		if ok {
			if base && !r.Pass {
				res.Regressions = append(res.Regressions, r.Schedule)
			}
			if !base && r.Pass {
				res.Improved = append(res.Improved, r.Schedule)
			}
		}
	}
	if len(res.Regressions) > 0 {
		res.RejectionReason = "regression"
		res.Detail = fmt.Sprintf("%d schedule(s) regressed", len(res.Regressions))
	}
	_ = appendPatchRecord(opts.Root, res)
	return res, nil
}

func hashRawPatch(raw string) string {
	sum := sha256.Sum256([]byte(normalizePatchText(raw)))
	return hex.EncodeToString(sum[:])[:8]
}

var patchRecordMu sync.Mutex
var worktreeMu sync.Mutex

func appendPatchRecord(root string, res PatchResult) error {
	patchRecordMu.Lock()
	defer patchRecordMu.Unlock()
	dir := filepath.Join(root, "agents", "results")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "patches.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(raw, '\n'))
	return err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
