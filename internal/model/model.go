package model

// Op is one client operation in a schedule.
type Op struct {
	ID     int    `json:"id"`
	At     int64  `json:"at"`
	Kind   string `json:"kind"` // put, get, delete
	Key    string `json:"key"`
	Value  string `json:"value,omitempty"`
	Client int    `json:"client"`
}

// Fault is one timed fault event.
type Fault struct {
	At   int64  `json:"at"`
	Kind string `json:"kind"` // crash, restart, partition, heal
	Node int    `json:"node,omitempty"`
	A    int    `json:"a,omitempty"`
	B    int    `json:"b,omitempty"`
}

// Schedule is a deterministic, seeded test case.
type Schedule struct {
	Seed   int64   `json:"seed"`
	Nodes  int     `json:"nodes"`
	Ops    []Op    `json:"ops"`
	Faults []Fault `json:"faults"`
}

// Entry is one line of a trace.
type Entry struct {
	At    int64  `json:"at"`
	Kind  string `json:"kind"`
	Node  int    `json:"node,omitempty"`
	From  int    `json:"from,omitempty"`
	To    int    `json:"to,omitempty"`
	OpID  int    `json:"op_id,omitempty"`
	Key   string `json:"key,omitempty"`
	Value string `json:"value,omitempty"`
	Text  string `json:"text,omitempty"`
}

// Verdict is the result of checking one trace.
type Verdict struct {
	Pass      bool   `json:"pass"`
	Invariant string `json:"invariant,omitempty"`
	Detail    string `json:"detail,omitempty"`
}
