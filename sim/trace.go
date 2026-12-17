package sim

import (
	"encoding/json"
	"io"
)

// Trace is the ordered output of one simulation run. A line's position in
// the JSONL encoding is its identity.
type Trace []Entry

// Entry is one line of a trace: either a store effect or a physics fact.
// Concrete entry types carry only the fields valid for their kind.
type Entry interface {
	isEntry()
	wire() entryWire
}

// entryWire is the flat JSON representation shared by all entry kinds.
// Pointer fields preserve meaningful zero values such as node 0 or found=false.
type entryWire struct {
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

// Store-effect entries.

type AcceptEntry struct {
	At   int64
	Node int
	Op   int
}

func (AcceptEntry) isEntry() {}
func (e AcceptEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "accept", Node: intPtr(e.Node), Op: intPtr(e.Op)}
}

type RejectEntry struct {
	At     int64
	Node   int
	Op     int
	Reason string
}

func (RejectEntry) isEntry() {}
func (e RejectEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "reject", Node: intPtr(e.Node), Op: intPtr(e.Op), Reason: e.Reason}
}

type SendEntry struct {
	At   int64
	From int
	To   int
	Msg  map[string]any
}

func (SendEntry) isEntry() {}
func (e SendEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "send", From: intPtr(e.From), To: intPtr(e.To), Msg: e.Msg}
}

type ConfirmEntry struct {
	At   int64
	From int
	To   int
	Op   int
}

func (ConfirmEntry) isEntry() {}
func (e ConfirmEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "confirm", From: intPtr(e.From), To: intPtr(e.To), Op: intPtr(e.Op)}
}

type AckEntry struct {
	At   int64
	Node int
	Op   int
}

func (AckEntry) isEntry() {}
func (e AckEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "ack", Node: intPtr(e.Node), Op: intPtr(e.Op)}
}

type ReadEntry struct {
	At    int64
	Node  int
	Op    int
	Value string
	Found bool
}

func (ReadEntry) isEntry() {}
func (e ReadEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "read", Node: intPtr(e.Node), Op: intPtr(e.Op), Value: stringPtr(e.Value), Found: boolPtr(e.Found)}
}

type ClaimCoordinationEntry struct {
	At    int64
	Node  int
	Epoch int
}

func (ClaimCoordinationEntry) isEntry() {}
func (e ClaimCoordinationEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "claim-coordination", Node: intPtr(e.Node), Epoch: intPtr(e.Epoch)}
}

type BallotEntry struct {
	At      int64
	From    int
	To      int
	Epoch   int
	Granted bool
}

func (BallotEntry) isEntry() {}
func (e BallotEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "ballot", From: intPtr(e.From), To: intPtr(e.To), Epoch: intPtr(e.Epoch), Granted: boolPtr(e.Granted)}
}

type DurableWriteEntry struct {
	At       int64
	Node     int
	Sequence int
	Epoch    int
}

func (DurableWriteEntry) isEntry() {}
func (e DurableWriteEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "durable-write", Node: intPtr(e.Node), Sequence: intPtr(e.Sequence), Epoch: intPtr(e.Epoch)}
}

type RecoverEntry struct {
	At    int64
	Node  int
	State any
}

func (RecoverEntry) isEntry() {}
func (e RecoverEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "recover", Node: intPtr(e.Node), State: e.State}
}

// Physics entries.

type CrashEntry struct {
	At   int64
	Node int
}

func (CrashEntry) isEntry() {}
func (e CrashEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "crash", Node: intPtr(e.Node)}
}

type RestartEntry struct {
	At   int64
	Node int
}

func (RestartEntry) isEntry() {}
func (e RestartEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "restart", Node: intPtr(e.Node)}
}

type PartitionEntry struct {
	At int64
	A  int
	B  int
}

func (PartitionEntry) isEntry() {}
func (e PartitionEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "partition", A: intPtr(e.A), B: intPtr(e.B)}
}

type HealEntry struct {
	At int64
	A  int
	B  int
}

func (HealEntry) isEntry() {}
func (e HealEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "heal", A: intPtr(e.A), B: intPtr(e.B)}
}

type DeliverEntry struct {
	At   int64
	From int
	To   int
}

func (DeliverEntry) isEntry() {}
func (e DeliverEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "deliver", From: intPtr(e.From), To: intPtr(e.To)}
}

type DropEntry struct {
	At   int64
	From int
	To   int
}

func (DropEntry) isEntry() {}
func (e DropEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "drop", From: intPtr(e.From), To: intPtr(e.To)}
}

type DelayEntry struct {
	At    int64
	From  int
	To    int
	Ticks int64
}

func (DelayEntry) isEntry() {}
func (e DelayEntry) wire() entryWire {
	return entryWire{At: e.At, Kind: "delay", From: intPtr(e.From), To: intPtr(e.To), Ticks: int64Ptr(e.Ticks)}
}

// EntryKind returns the trace kind name of an entry.
func EntryKind(e Entry) string {
	if e == nil {
		return ""
	}
	return e.wire().Kind
}

// EntryOp returns the client operation id carried by an entry, if any.
func EntryOp(e Entry) (int, bool) {
	switch e := e.(type) {
	case AcceptEntry:
		return e.Op, true
	case RejectEntry:
		return e.Op, true
	case ConfirmEntry:
		return e.Op, true
	case AckEntry:
		return e.Op, true
	case ReadEntry:
		return e.Op, true
	default:
		return 0, false
	}
}

// EntryNode returns the node carried by an entry, if any.
func EntryNode(e Entry) (int, bool) {
	switch e := e.(type) {
	case AcceptEntry:
		return e.Node, true
	case RejectEntry:
		return e.Node, true
	case AckEntry:
		return e.Node, true
	case ReadEntry:
		return e.Node, true
	case ClaimCoordinationEntry:
		return e.Node, true
	case DurableWriteEntry:
		return e.Node, true
	case RecoverEntry:
		return e.Node, true
	case CrashEntry:
		return e.Node, true
	case RestartEntry:
		return e.Node, true
	default:
		return 0, false
	}
}

// JSONL encodes the trace as one JSON object per line.
func (t Trace) JSONL() ([]byte, error) {
	var out []byte
	for _, entry := range t {
		if entry == nil {
			continue
		}
		line, err := json.Marshal(entry.wire())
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
