package sim

import "github.com/adarsh-kishore786/kintsugi/store"

// effectToEntry converts a store-emitted effect into a trace entry,
// stamping the simulator's current virtual tick. Only the store-effect
// vocabulary is accepted; anything else (including physics kinds) is
// rejected so the store cannot forge simulator-authored evidence.
// Protocols may use any subset of this vocabulary.
func effectToEntry(at int64, effect store.Effect) (Entry, bool) {
	entry := Entry{At: at, Kind: effect.Kind}

	switch effect.Kind {
	case "accept", "ack":
		entry.Node = intPtr(effect.Node)
		entry.Op = intPtr(effect.Op)

	case "reject":
		entry.Node = intPtr(effect.Node)
		entry.Op = intPtr(effect.Op)
		entry.Reason = effect.Reason

	case "read":
		entry.Node = intPtr(effect.Node)
		entry.Op = intPtr(effect.Op)
		entry.Value = stringPtr(effect.Value)
		entry.Found = boolPtr(effect.Found)

	case "send":
		entry.From = intPtr(effect.From)
		entry.To = intPtr(effect.To)
		entry.Msg = copyMsg(effect.Msg)

	case "confirm":
		entry.From = intPtr(effect.From)
		entry.To = intPtr(effect.To)
		entry.Op = intPtr(effect.Op)

	case "claim-coordination":
		entry.Node = intPtr(effect.Node)
		entry.Epoch = intPtr(effect.Epoch)

	case "ballot":
		entry.From = intPtr(effect.From)
		entry.To = intPtr(effect.To)
		entry.Epoch = intPtr(effect.Epoch)
		entry.Granted = boolPtr(effect.Granted)

	case "durable-write":
		entry.Node = intPtr(effect.Node)
		entry.Sequence = intPtr(effect.Sequence)
		entry.Epoch = intPtr(effect.Epoch)

	case "recover":
		entry.Node = intPtr(effect.Node)
		entry.State = effect.State

	default:
		return Entry{}, false
	}

	return entry, true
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
		switch val := v.(type) {
		case map[string]any:
			out[k] = copyMsg(val)
		case []any:
			out[k] = copySlice(val)
		default:
			out[k] = val
		}
	}
	return out
}

func copySlice(in []any) []any {
	if in == nil {
		return nil
	}
	out := make([]any, len(in))
	for i, v := range in {
		switch val := v.(type) {
		case map[string]any:
			out[i] = copyMsg(val)
		case []any:
			out[i] = copySlice(val)
		default:
			out[i] = val
		}
	}
	return out
}
