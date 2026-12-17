package internal

// Verdict is the result of checking one trace against the invariants.
// A passing verdict needs no other fields.
type Verdict struct {
	Pass      bool   `json:"pass"`
	Invariant string `json:"invariant,omitempty"`
	Op        int    `json:"op,omitempty"`
	TraceLine int    `json:"trace_line,omitempty"`
	Detail    string `json:"detail,omitempty"`
}
