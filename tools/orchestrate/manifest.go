// Package orchestrate implements the orchestrate-side CLI backends:
// the admission door, feedback records, patch scoring, the generation
// loop, and the read-only dashboard server.
package orchestrate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ManifestEntry is one line of suites/manifest.jsonl.
type ManifestEntry struct {
	Hash       string `json:"hash"`
	Generation int    `json:"generation"`
	Provenance any    `json:"provenance,omitempty"`
}

// ManifestPath returns the suite manifest path under root.
func ManifestPath(root string) string {
	return filepath.Join(root, "suites", "manifest.jsonl")
}

// LoadManifest reads the suite manifest. A missing manifest is an empty
// manifest, not an error.
func LoadManifest(path string) ([]ManifestEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var out []ManifestEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e ManifestEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("manifest %s: %w", path, err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// AppendManifest appends one entry as a JSON line. The manifest is
// append-only; existing lines are never rewritten.
func AppendManifest(path string, entry ManifestEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(raw, '\n'))
	return err
}

// ParseProposal decodes one proposal file into its schedule plus its
// provenance (every top-level field beside "schedule"). A pure schedule
// JSON document has no provenance.
func ParseProposal(data []byte) (scheduleRaw json.RawMessage, provenance any, err error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, nil, fmt.Errorf("parse proposal: %w", err)
	}
	scheduleRaw, ok := envelope["schedule"]
	if ok {
		trimmed := bytes.TrimSpace(scheduleRaw)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			return nil, nil, fmt.Errorf("parse proposal: missing schedule")
		}
	} else {
		scheduleRaw = json.RawMessage(data)
	}

	rest := make(map[string]any, len(envelope))
	for k, v := range envelope {
		if k == "schedule" {
			continue
		}
		var val any
		if json.Unmarshal(v, &val) == nil {
			rest[k] = val
		} else {
			rest[k] = string(v)
		}
	}
	if len(rest) > 0 {
		provenance = rest
	}
	return scheduleRaw, provenance, nil
}

// existingScheduleHashes returns the content hashes of every schedule file
// in the given suite directories (deterministic order).
func existingScheduleHashes(dirs ...string) map[string]bool {
	out := make(map[string]bool)
	for _, dir := range dirs {
		paths, _ := scheduleFiles(dir)
		for _, path := range paths {
			h, err := hashFile(path)
			if err == nil {
				out[h] = true
			}
		}
	}
	return out
}

// scheduleFiles returns the sorted .json files in dir.
func scheduleFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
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

func hashFile(path string) (string, error) {
	h, err := scheduleHash(path)
	if err != nil {
		return "", err
	}
	return h, nil
}
