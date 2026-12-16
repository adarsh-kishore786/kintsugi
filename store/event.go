package store

// Event is one input to the store state machine.
type Event struct {
	Kind   string // put, get, delete (later: deliver, crash, restart, ...)
	Node   int    // node the event is addressed to
	Op     int    // client operation id
	Client int    // client session id
	Key    string
	Value  string
	From   int
	To     int
	Msg    map[string]any
}

// Effect is one decision emitted by the store for the simulator to record.
type Effect struct {
	Kind   string
	Node   int
	Op     int
	Reason string
	From   int
	To     int
	Msg    map[string]any
	Value  string
	Found  bool

	// Epoch, Granted, and Sequence are optional protocol metadata used by
	// some coordination or history designs. Leaderless or other designs
	// need not populate them.
	Epoch    int
	Granted  bool
	Sequence int

	State any
}
