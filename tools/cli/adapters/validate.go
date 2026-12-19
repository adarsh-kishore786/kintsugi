package adapters

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/cli"
)

type validateEntry struct {
	attack.Decision
	Proposal string `json:"proposal"`
}

func Validate(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "attack validate")
	var proposal string
	var generation int
	var jsonOut bool
	fs.StringVar(&proposal, "proposal", "", "proposal file, directory, or stdin")
	fs.IntVar(&generation, "generation", 0, "optional generation for the quota check")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("proposal", proposal); err != nil {
		return cli.WriteError(ctx, err)
	}
	if generation < 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "flag --generation must be >= 0"})
	}

	opts := attack.ValidateOptions{
		ExistingHashes: existingScheduleHashes(),
	}
	if generation > 0 {
		priorAdmitted := 0
		for _, entry := range loadManifestEntries() {
			if entry.Generation == generation {
				priorAdmitted++
			}
		}
		opts.Generation = generation
		opts.Submitted = priorAdmitted
		opts.Admitted = priorAdmitted
		opts.SuiteSize = suiteSize("suites/train")
	}

	if proposal == "stdin" || proposal == "-" {
		data, err := io.ReadAll(ctx.Stdin)
		if err != nil {
			return cli.WriteError(ctx, err)
		}
		s, err := parseProposal(data)
		if err != nil {
			return cli.WriteError(ctx, err)
		}
		decision := attack.ValidateWithOptions(s, opts)
		return renderSingleDecision(ctx, jsonOut, decision)
	}

	info, err := os.Stat(proposal)
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if !info.IsDir() {
		data, err := os.ReadFile(proposal)
		if err != nil {
			return cli.WriteError(ctx, err)
		}
		s, err := parseProposal(data)
		if err != nil {
			return cli.WriteError(ctx, err)
		}
		decision := attack.ValidateWithOptions(s, opts)
		return renderSingleDecision(ctx, jsonOut, decision)
	}

	entries, err := os.ReadDir(proposal)
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	if len(names) == 0 {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: fmt.Sprintf("no proposal files in %s", proposal)})
	}

	results := make([]validateEntry, 0, len(names))
	anyInvalid := false
	for _, name := range names {
		path := filepath.Join(proposal, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return cli.WriteError(ctx, err)
		}
		s, err := parseProposal(data)
		if err != nil {
			return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: fmt.Sprintf("%s: %v", path, err)})
		}
		decision := attack.ValidateWithOptions(s, opts)
		results = append(results, validateEntry{Decision: decision, Proposal: path})
		if !decision.Valid {
			anyInvalid = true
		} else {
			// Mirror orchestrate admit: a valid proposal in a batch
			// deduplicates later identical entries and (when generation
			// is given) consumes one generation slot.
			if h, herr := attack.ContentHash(s); herr == nil {
				opts.ExistingHashes[h] = true
			}
			if generation > 0 {
				opts.Submitted++
				opts.Admitted++
				opts.SuiteSize++
			}
		}
	}
	if jsonOut {
		if err := cli.WriteJSON(ctx, results); err != nil {
			return cli.WriteError(ctx, err)
		}
	} else {
		for _, entry := range results {
			fmt.Fprintf(ctx.Stdout, "%s: %s\n", entry.Proposal, formatDecision(entry.Decision))
		}
	}
	if anyInvalid {
		return 1
	}
	return 0
}

func parseProposal(data []byte) (sim.Schedule, error) {
	var envelope struct {
		Schedule json.RawMessage `json:"schedule"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return sim.Schedule{}, fmt.Errorf("parse proposal: %w", err)
	}
	raw := bytes.TrimSpace(envelope.Schedule)
	if len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		data = raw
	}
	s, err := sim.ParseSchedule(data)
	if err != nil {
		return sim.Schedule{}, err
	}
	return s, nil
}

func existingScheduleHashes() map[string]bool {
	out := make(map[string]bool)
	for _, dir := range []string{"suites/train", "suites/heldout", filepath.Join("agents", "suite", "train")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			s, err := sim.LoadSchedule(filepath.Join(dir, entry.Name()))
			if err != nil {
				continue
			}
			h, err := attack.ContentHash(s)
			if err != nil {
				continue
			}
			out[h] = true
		}
	}
	for _, entry := range loadManifestEntries() {
		if entry.Hash != "" {
			out[entry.Hash] = true
		}
	}
	return out
}

type manifestEntry struct {
	Hash       string `json:"hash"`
	Generation int    `json:"generation"`
}

// loadManifestEntries reads the suite manifests if present. The tool
// works blindly over explicit suite state; missing manifests are fine.
func loadManifestEntries() []manifestEntry {
	var out []manifestEntry
	for _, path := range []string{filepath.Join("suites", "manifest.jsonl"), filepath.Join("agents", "suite", "manifest.jsonl")} {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var e manifestEntry
			if json.Unmarshal([]byte(line), &e) == nil {
				out = append(out, e)
			}
		}
		_ = f.Close()
	}
	return out
}

func suiteSize(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			n++
		}
	}
	return n
}

func renderSingleDecision(ctx *cli.Context, jsonOut bool, decision attack.Decision) int {
	if jsonOut {
		if err := cli.WriteJSON(ctx, decision); err != nil {
			return cli.WriteError(ctx, err)
		}
	} else {
		fmt.Fprintln(ctx.Stdout, formatDecision(decision))
	}
	if !decision.Valid {
		return 1
	}
	return 0
}

func formatDecision(decision attack.Decision) string {
	if decision.Valid {
		return "VALID"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "INVALID codes=%s", strings.Join(decision.Codes, ","))
	for _, issue := range decision.Issues {
		if issue.Event != nil {
			fmt.Fprintf(&b, "\n  [%s] event=%d: %s", issue.Code, *issue.Event, issue.Detail)
		} else {
			fmt.Fprintf(&b, "\n  [%s]: %s", issue.Code, issue.Detail)
		}
	}
	return b.String()
}
