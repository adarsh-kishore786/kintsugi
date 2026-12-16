package sim

import (
	"encoding/json"
	"io"
)

// Trace is the ordered output of one simulation run. A line's position in
// the JSONL encoding is its identity.
type Trace []Entry

// Entry is one line of a trace: either a store effect or a physics fact.
//
// Pointer fields are used for identity-bearing fields so that zero values
// such as node 0, op 0, or found=false are still encoded.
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

	// Epoch, Granted, and Sequence are optional fields for store effects
	// that model coordination or history metadata. Protocols that do not
	// use them leave them unset.
	Epoch    *int  `json:"epoch,omitempty"`
	Granted  *bool `json:"granted,omitempty"`
	Sequence *int  `json:"sequence,omitempty"`

	State any    `json:"state,omitempty"`
	A     *int   `json:"a,omitempty"`
	B     *int   `json:"b,omitempty"`
	Ticks *int64 `json:"ticks,omitempty"`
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

// WriteJSONL writes the trace as JSONL to w.
func (t Trace) WriteJSONL(w io.Writer) error {
	data, err := t.JSONL()
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func intPtr(v int) *int          { return &v }
func int64Ptr(v int64) *int64    { return &v }
func boolPtr(v bool) *bool       { return &v }
func stringPtr(v string) *string { return &v }
