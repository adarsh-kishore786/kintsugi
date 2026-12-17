package sim

import "github.com/adarsh-kishore786/kintsugi/store"

// effectToEntry converts a store-emitted effect into a trace entry,
// stamping the simulator's current virtual tick. Only the store-effect
// vocabulary is accepted; physics entries cannot be authored by the store.
func effectToEntry(at int64, effect store.Effect) (Entry, bool) {
	switch e := effect.(type) {
	case store.Accept:
		return AcceptEntry{At: at, Node: e.Node, Op: e.Op}, true
	case *store.Accept:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	case store.Reject:
		return RejectEntry{At: at, Node: e.Node, Op: e.Op, Reason: e.Reason}, true
	case *store.Reject:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	case store.Send:
		return SendEntry{At: at, From: e.From, To: e.To, Msg: copyMsg(e.Msg)}, true
	case *store.Send:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	case store.Confirm:
		return ConfirmEntry{At: at, From: e.From, To: e.To, Op: e.Op}, true
	case *store.Confirm:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	case store.Ack:
		return AckEntry{At: at, Node: e.Node, Op: e.Op}, true
	case *store.Ack:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	case store.Read:
		return ReadEntry{At: at, Node: e.Node, Op: e.Op, Value: e.Value, Found: e.Found}, true
	case *store.Read:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	case store.ClaimCoordination:
		return ClaimCoordinationEntry{At: at, Node: e.Node, Epoch: e.Epoch}, true
	case *store.ClaimCoordination:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	case store.Ballot:
		return BallotEntry{At: at, From: e.From, To: e.To, Epoch: e.Epoch, Granted: e.Granted}, true
	case *store.Ballot:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	case store.DurableWrite:
		return DurableWriteEntry{At: at, Node: e.Node, Sequence: e.Sequence, Epoch: e.Epoch}, true
	case *store.DurableWrite:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	case store.Recover:
		return RecoverEntry{At: at, Node: e.Node, State: copyValue(e.State)}, true
	case *store.Recover:
		if e == nil {
			return nil, false
		}
		return effectToEntry(at, *e)

	default:
		return nil, false
	}
}

// sendFields extracts delivery fields from a Send effect, if effect is one.
func sendFields(effect store.Effect) (from, to int, msg map[string]any, ok bool) {
	switch e := effect.(type) {
	case store.Send:
		return e.From, e.To, e.Msg, true
	case *store.Send:
		if e == nil {
			return 0, 0, nil, false
		}
		return e.From, e.To, e.Msg, true
	default:
		return 0, 0, nil, false
	}
}

// copyMsg freezes a message payload at emission/scheduling time so later
// store-side mutation cannot change already-recorded trace evidence or an
// in-flight delivery.
func copyMsg(msg map[string]any) map[string]any {
	if msg == nil {
		return nil
	}
	out := make(map[string]any, len(msg))
	for k, v := range msg {
		out[k] = copyValue(v)
	}
	return out
}

func copySlice(in []any) []any {
	if in == nil {
		return nil
	}
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = copyValue(v)
	}
	return out
}

func copyValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return copyMsg(val)
	case []any:
		return copySlice(val)
	default:
		return val
	}
}
