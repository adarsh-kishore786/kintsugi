package store

// Event is one input to the store state machine.
type Event interface {
	isEvent()
}

// PutEvent is a client put addressed to Node.
type PutEvent struct {
	Node   int
	Op     int
	Client int
	Key    string
	Value  string
}

func (PutEvent) isEvent() {}

// GetEvent is a client get addressed to Node.
type GetEvent struct {
	Node   int
	Op     int
	Client int
	Key    string
}

func (GetEvent) isEvent() {}

// DeleteEvent is a client delete addressed to Node.
type DeleteEvent struct {
	Node   int
	Op     int
	Client int
	Key    string
}

func (DeleteEvent) isEvent() {}

// DeliverEvent is a message delivered to Node.
type DeliverEvent struct {
	Node int
	From int
	To   int
	Op   int
	Msg  map[string]any
}

func (DeliverEvent) isEvent() {}

// RestartEvent is delivered when a crashed node boots again.
type RestartEvent struct {
	Node int
}

func (RestartEvent) isEvent() {}
