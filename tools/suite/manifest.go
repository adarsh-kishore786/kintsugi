// Package suite holds the shared suite manifest and proposal-envelope
// format used by the infra admission door and the tool's dry-run
// validator.
package suite

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
func AppendManifest(path string, e ManifestEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(e)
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

// ParseProposal decodes a proposal envelope into its schedule plus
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
