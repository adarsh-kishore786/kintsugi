// Package verify contains the real schedule runner, trace checker and
// replay checker for Kintsugi.
package verify

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Trace is the ordered output of one simulation run. A line's position in
// the JSONL encoding is its identity.
type Trace []Entry

// Entry is one decoded JSONL trace line: either a store effect or a
// physics fact. Pointer fields preserve meaningful zero values such as
// node 0 or found=false.
type Entry struct {
	At     int64          `json:"at"`
	Kind   string         `json:"kind"`
	Node   *int           `json:"node,omitempty"`
	Op     *int           `json:"op,omitempty"`
	From   *int           `json:"from,omitempty"`
	To     *int           `json:"to,omitempty"`
	Msg    map[string]any `json:"msg,omitempty"`
	Reason string         `json:"reason,omitempty"`
	Value  *string        `json:"value,omitempty"`
	Found  *bool          `json:"found,omitempty"`

	Epoch    *int  `json:"epoch,omitempty"`
	Granted  *bool `json:"granted,omitempty"`
	Sequence *int  `json:"sequence,omitempty"`

	State any    `json:"state,omitempty"`
	A     *int   `json:"a,omitempty"`
	B     *int   `json:"b,omitempty"`
	Ticks *int64 `json:"ticks,omitempty"`
}

// ParseTrace decodes a JSONL trace from r. Each non-empty line must be one
// JSON object with at least a kind field.
func ParseTrace(r io.Reader) (Trace, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	trace := Trace{}
	line := 0
	for sc.Scan() {
		line++
		raw := sc.Bytes()
		if len(bytes.TrimSpace(raw)) == 0 {
			return nil, fmt.Errorf("line %d: empty trace entry", line)
		}

		var entry Entry
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if entry.Kind == "" {
			return nil, fmt.Errorf("line %d: missing kind", line)
		}
		trace = append(trace, entry)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("line %d: %w", line+1, err)
	}
	return trace, nil
}

// JSONL encodes the trace as one JSON object per line.
func (t Trace) JSONL() ([]byte, error) {
	var out []byte
	for _, entry := range t {
		line, err := json.Marshal(entry)
		if err != nil {
			return nil, err
		}
		out = append(out, line...)
		out = append(out, '\n')
	}
	return out, nil
}

// LoadTrace reads and decodes a JSONL trace file.
func LoadTrace(path string) (Trace, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	trace, err := ParseTrace(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return trace, nil
}
