package store

// Effect is one decision emitted by the store for the simulator to record.
// Concrete effect types below carry only the fields valid for their kind.
type Effect interface {
	isEffect()
}

// Accept is emitted when a node takes an operation in.
type Accept struct {
	Node int
	Op   int
}

func (Accept) isEffect() {}

// Reject is emitted when a node refuses an operation.
type Reject struct {
	Node   int
	Op     int
	Reason string
}

func (Reject) isEffect() {}

// Send is emitted when the store sends a protocol message.
type Send struct {
	From int
	To   int
	Msg  map[string]any
}

func (Send) isEffect() {}

// Confirm is emitted when a node confirms receipt of a message to its sender.
type Confirm struct {
	From int
	To   int
	Op   int
}

func (Confirm) isEffect() {}

// Ack is the promise moment for an acknowledged client operation.
type Ack struct {
	Node int
	Op   int
}

func (Ack) isEffect() {}

// Read is emitted when a get is answered.
type Read struct {
	Node  int
	Op    int
	Value string
	Found bool
}

func (Read) isEffect() {}

// ClaimCoordination is emitted when a node claims coordination for an epoch.
type ClaimCoordination struct {
	Node  int
	Epoch int
}

func (ClaimCoordination) isEffect() {}

// Ballot is emitted when a peer responds to a coordination claim.
type Ballot struct {
	From    int
	To      int
	Epoch   int
	Granted bool
}

func (Ballot) isEffect() {}

// DurableWrite is emitted when a write becomes durable on a node.
type DurableWrite struct {
	Node     int
	Sequence int
	Epoch    int
}

func (DurableWrite) isEffect() {}

// Recover is emitted with the state a restarted node recovered.
type Recover struct {
	Node  int
	State any
}

func (Recover) isEffect() {}
