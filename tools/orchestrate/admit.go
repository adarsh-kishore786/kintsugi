package orchestrate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
)

// AdmitOptions configures one orchestrate admit invocation.
type AdmitOptions struct {
	Root       string
	Proposals  string
	Generation int

	// Files optionally restricts the batch to an explicit proposal list.
	// It is used by the loop's deterministic rate control; the CLI leaves
	// it nil and reads the whole --proposals directory.
	Files []string
}

// AdmitRecord is the admission decision for one proposal.
type AdmitRecord struct {
	Proposal   string         `json:"proposal"`
	Hash       string         `json:"hash,omitempty"`
	Status     string         `json:"status"` // admitted | duplicate | rejected
	Codes      []string       `json:"codes,omitempty"`
	Issues     []attack.Issue `json:"issues,omitempty"`
	Provenance any            `json:"provenance,omitempty"`
}

// AdmitResult summarizes one admission batch.
type AdmitResult struct {
	Generation int           `json:"generation"`
	Admitted   []string      `json:"admitted"`
	Duplicates []string      `json:"duplicates"`
	Records    []AdmitRecord `json:"records"`
}

// Admit validates a proposal directory, dedups against the train and
// held-out suites plus the batch, applies the per-generation quota and
// suite ceiling, and appends survivors to suites/train plus the manifest.
func Admit(opts AdmitOptions) (AdmitResult, error) {
	if opts.Generation <= 0 {
		return AdmitResult{}, fmt.Errorf("generation must be > 0")
	}
	trainDir := filepath.Join(opts.Root, "suites", "train")
	heldoutDir := filepath.Join(opts.Root, "suites", "heldout")
	manifestPath := ManifestPath(opts.Root)

	var paths []string
	var err error
	if len(opts.Files) > 0 {
		paths = append([]string(nil), opts.Files...)
		sort.Strings(paths)
	} else {
		paths, err = scheduleFiles(opts.Proposals)
		if err != nil {
			return AdmitResult{}, err
		}
	}
	if len(paths) == 0 {
		return AdmitResult{}, fmt.Errorf("no proposal files in %s", opts.Proposals)
	}

	existing := existingScheduleHashes(trainDir, heldoutDir)
	manifest, err := LoadManifest(manifestPath)
	if err != nil {
		return AdmitResult{}, err
	}
	for _, e := range manifest {
		existing[e.Hash] = true
	}
	priorAdmitted := 0
	for _, e := range manifest {
		if e.Generation == opts.Generation {
			priorAdmitted++
		}
	}

	type candidate struct {
		path       string
		hash       string
		schedule   sim.Schedule
		provenance any
	}
	var candidates []candidate
	res := AdmitResult{
		Generation: opts.Generation,
		Admitted:   []string{},
		Duplicates: []string{},
		Records:    make([]AdmitRecord, 0, len(paths)),
	}

	// Phase 1: validate every proposal (schema, limits, physics legality,
	// non-degeneracy). Dedup and quota come after sorting.
	byPath := make(map[string]AdmitRecord, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return AdmitResult{}, err
		}
		scheduleRaw, provenance, err := ParseProposal(data)
		if err != nil {
			return AdmitResult{}, fmt.Errorf("%s: %w", path, err)
		}
		s, err := sim.ParseSchedule(scheduleRaw)
		if err != nil {
			return AdmitResult{}, fmt.Errorf("%s: %w", path, err)
		}
		decision := attack.ValidateWithOptions(s, attack.ValidateOptions{})
		rec := AdmitRecord{Proposal: path, Provenance: provenance}
		if !decision.Valid {
			rec.Status = "rejected"
			rec.Codes = decision.Codes
			rec.Issues = decision.Issues
			byPath[path] = rec
			continue
		}
		hash, err := attack.ContentHash(s)
		if err != nil {
			return AdmitResult{}, err
		}
		rec.Hash = hash
		byPath[path] = rec
		candidates = append(candidates, candidate{path: path, hash: hash, schedule: s, provenance: provenance})
	}

	// Phase 2: sort by content hash, then dedup against the suites, the
	// manifest, and earlier entries in this batch.
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].hash != candidates[j].hash {
			return candidates[i].hash < candidates[j].hash
		}
		return candidates[i].path < candidates[j].path
	})
	seen := make(map[string]bool, len(existing)+len(candidates))
	for h := range existing {
		seen[h] = true
	}
	var unique []candidate
	for _, c := range candidates {
		rec := byPath[c.path]
		if seen[c.hash] {
			rec.Status = "duplicate"
			byPath[c.path] = rec
			continue
		}
		seen[c.hash] = true
		unique = append(unique, c)
	}

	suiteSize := len(existingScheduleHashes(trainDir))
	admitted := priorAdmitted
	submitted := priorAdmitted
	var survivors []candidate
	for _, c := range unique {
		rec := byPath[c.path]
		// Phase 3: quota and suite ceiling. Submitted counts every
		// candidate considered in this generation so far (before the
		// current one), matching CheckQuota's "one more proposal" API.
		fail := attack.CheckQuota(attack.QuotaUsage{
			Submitted: submitted,
			Admitted:  admitted,
			SuiteSize: suiteSize,
		})
		submitted++
		if fail != nil {
			rec.Status = "rejected"
			rec.Codes = []string{fail.Code}
			rec.Issues = []attack.Issue{{Code: fail.Code, Detail: fail.Detail}}
			byPath[c.path] = rec
			continue
		}
		survivors = append(survivors, c)
		admitted++
		suiteSize++
	}

	// Phase 4: append survivors (create-only) plus one manifest line each.
	for _, c := range survivors {
		path := filepath.Join(trainDir, c.hash+".json")
		if err := os.MkdirAll(trainDir, 0o755); err != nil {
			return AdmitResult{}, err
		}
		raw, err := json.MarshalIndent(c.schedule, "", "  ")
		if err != nil {
			return AdmitResult{}, err
		}
		raw = append(raw, '\n')
		if err := writeCreateOnly(path, raw); err != nil {
			return AdmitResult{}, err
		}
		if err := AppendManifest(manifestPath, ManifestEntry{
			Hash:       c.hash,
			Generation: opts.Generation,
			Provenance: c.provenance,
		}); err != nil {
			return AdmitResult{}, err
		}
		rec := byPath[c.path]
		rec.Status = "admitted"
		byPath[c.path] = rec
		res.Admitted = append(res.Admitted, c.hash)
	}

	for _, path := range paths {
		rec := byPath[path]
		switch rec.Status {
		case "duplicate":
			res.Duplicates = append(res.Duplicates, rec.Hash)
		}
		res.Records = append(res.Records, rec)
	}
	return res, nil
}

// RejectedOutright reports whether at least one proposal was rejected
// outright (invalid, quota, or ceiling), as opposed to a duplicate.
func (r AdmitResult) RejectedOutright() bool {
	for _, rec := range r.Records {
		if rec.Status == "rejected" {
			return true
		}
	}
	return false
}

func scheduleHash(path string) (string, error) {
	s, err := sim.LoadSchedule(path)
	if err != nil {
		return "", err
	}
	return attack.ContentHash(s)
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

// suiteDir resolves a suite name or path under root.
func suiteDir(root, suite string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(suite)) {
	case "train":
		if dir := filepath.Join(root, "suites", "train"); dirExists(dir) {
			return dir, nil
		}
		if dir := filepath.Join(root, "agents", "suite", "train"); dirExists(dir) {
			return dir, nil
		}
		return "", fmt.Errorf("train suite not found under %s", root)
	case "heldout":
		if dir := filepath.Join(root, "suites", "heldout"); dirExists(dir) {
			return dir, nil
		}
		return "", fmt.Errorf("held-out suite not found under %s", root)
	case "":
		return "", fmt.Errorf("suite must be train or heldout")
	}
	if filepath.IsAbs(suite) {
		if dirExists(suite) {
			return filepath.Clean(suite), nil
		}
		return "", fmt.Errorf("suite directory %s not found", suite)
	}
	clean := filepath.Clean(suite)
	if dirExists(clean) {
		return clean, nil
	}
	joined := filepath.Join(root, clean)
	if dirExists(joined) {
		return joined, nil
	}
	return "", fmt.Errorf("suite directory %s not found", suite)
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
