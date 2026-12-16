package sim

import "github.com/adarsh-kishore786/kintsugi/store"

// effectToEntry converts a store-emitted effect into a trace entry,
// stamping the simulator's current virtual tick. Only the store-effect
// vocabulary is accepted; anything else (including physics kinds) is
// rejected so the store cannot forge simulator-authored evidence.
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
		entry.Msg = effect.Msg

	case "confirm":
		entry.From = intPtr(effect.From)
		entry.To = intPtr(effect.To)
		entry.Op = intPtr(effect.Op)

	case "claim-leader":
		entry.Node = intPtr(effect.Node)
		entry.Term = intPtr(effect.Term)

	case "vote":
		entry.From = intPtr(effect.From)
		entry.To = intPtr(effect.To)
		entry.Term = intPtr(effect.Term)
		entry.Granted = boolPtr(effect.Granted)

	case "commit":
		entry.Node = intPtr(effect.Node)
		entry.Index = intPtr(effect.Index)
		entry.Term = intPtr(effect.Term)

	case "recover":
		entry.Node = intPtr(effect.Node)
		entry.State = effect.State

	default:
		return Entry{}, false
	}

	return entry, true
}
