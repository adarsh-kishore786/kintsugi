// Package tools is the harness's deterministic tools layer.
//
// One interface (Tools) wraps every testbed operation the loops need:
// run the suite, validate/admit schedules, evaluate a candidate patch
// through the cascade, and read the bounds. The placeholder
// implementation below uses the dev-only devcheck package and temp-copy
// evaluation until infra's `kintsugi` command backends land; swapping it
// is a manual change behind this seam (no auto-detection).
package tools

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Patch is a parsed set of edits to files under store/.
//
// Supported model output formats (fences and prose around blocks are
// ignored):
//
//	FILE: store/step.go
//	<<<<<<< SEARCH
//	exact old lines
//	=======
//	replacement lines
//	>>>>>>> REPLACE
//
// or, for whole-file rewrites:
//
//	FILE: store/step.go
//	<<<<<<< FULL
//	complete new file content
//	>>>>>>> END
type Patch struct {
	edits []patchEdit
	raw   string
}

type patchEdit struct {
	file    string
	full    bool
	search  string
	replace string
}

// Raw returns the original text the patch was parsed from.
func (p *Patch) Raw() string { return p.raw }

// ParsePatch parses edit blocks from model output.
func ParsePatch(text string) (*Patch, error) {
	raw := text
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")

	p := &Patch{raw: raw}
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
				return nil, fmt.Errorf("patch: SEARCH block before any FILE: marker (line %d)", i+1)
			}
			searchStart := i + 1
			j := searchStart
			for j < len(lines) && strings.TrimSpace(lines[j]) != "=======" {
				j++
			}
			if j >= len(lines) {
				return nil, fmt.Errorf("patch: unterminated SEARCH block (line %d)", i+1)
			}
			sep := j
			k := sep + 1
			for k < len(lines) && strings.TrimSpace(lines[k]) != ">>>>>>> REPLACE" {
				k++
			}
			if k >= len(lines) {
				return nil, fmt.Errorf("patch: unterminated REPLACE block (line %d)", i+1)
			}
			p.edits = append(p.edits, patchEdit{
				file:    currentFile,
				search:  strings.Join(lines[searchStart:sep], "\n"),
				replace: strings.Join(lines[sep+1:k], "\n"),
			})
			i = k + 1

		case "<<<<<<< FULL":
			if currentFile == "" {
				return nil, fmt.Errorf("patch: FULL block before any FILE: marker (line %d)", i+1)
			}
			start := i + 1
			j := start
			for j < len(lines) && strings.TrimSpace(lines[j]) != ">>>>>>> END" {
				j++
			}
			if j >= len(lines) {
				return nil, fmt.Errorf("patch: unterminated FULL block (line %d)", i+1)
			}
			p.edits = append(p.edits, patchEdit{
				file:    currentFile,
				full:    true,
				replace: strings.Join(lines[start:j], "\n"),
			})
			i = j + 1

		default:
			i++
		}
	}

	if len(p.edits) == 0 {
		return nil, fmt.Errorf("patch: no edit blocks found")
	}
	for _, e := range p.edits {
		if err := validateStorePath(e.file); err != nil {
			return nil, err
		}
	}
	return p, nil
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

// validateStorePath enforces the agent write scope: store/ only.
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

// ApplyToDir applies the patch to files under root. Returns changed files
// (sorted).
func (p *Patch) ApplyToDir(root string) ([]string, error) {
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
			return nil, fmt.Errorf("patch: read %s: %w", e.file, err)
		}
		orig := strings.ReplaceAll(string(raw), "\r\n", "\n")
		updated, ok := replaceOnce(orig, e.search, e.replace)
		if !ok {
			return nil, fmt.Errorf("patch: SEARCH block not found in %s", e.file)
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

// replaceOnce tries an exact match first, then a whitespace-tolerant match.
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
		if len(searchLines[0]) == 0 || len(searchLines[0]) == len(strings.TrimLeft(searchLines[0], " \t")) {
			indent := textLines[i][:len(textLines[i])-len(strings.TrimLeft(textLines[i], " \t"))]
			for k := range repLines {
				if repLines[k] != "" {
					repLines[k] = indent + strings.TrimLeft(repLines[k], " \t")
				}
			}
		}
		out := append([]string{}, textLines[:i]...)
		out = append(out, repLines...)
		out = append(out, textLines[i+len(searchLines):]...)
		return strings.Join(out, "\n"), true
	}
	return text, false
}

// Hash returns a short stable hash of the normalized patch text.
func (p *Patch) Hash() string {
	h := sha256.Sum256([]byte(normalizePatchText(p.raw)))
	return hex.EncodeToString(h[:8])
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

// ChangedFiles lists the store/ files referenced by the patch.
func (p *Patch) ChangedFiles() []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range p.edits {
		if !seen[e.file] {
			seen[e.file] = true
			out = append(out, e.file)
		}
	}
	sort.Strings(out)
	return out
}
