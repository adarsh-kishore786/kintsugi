package store

// Step advances the store by one event and returns the effects it emitted.
// The simulator owns physical facts and event delivery; the store owns
// every decision here.
func (c *Cluster) Step(event Event) []Effect {
	switch event.Kind {
	case "put":
		if c.Put(event.Key, event.Value) {
			return []Effect{
				{Kind: "accept", Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{{Kind: "reject", Node: event.Node, Op: event.Op, Reason: "refused"}}

	case "get":
		value, found := c.Get(event.Key)
		return []Effect{{
			Kind:  "read",
			Node:  event.Node,
			Op:    event.Op,
			Value: value,
			Found: found,
		}}

	case "delete":
		if c.Delete(event.Key) {
			return []Effect{
				{Kind: "accept", Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{{Kind: "reject", Node: event.Node, Op: event.Op, Reason: "refused"}}

	case "restart":
		// The node is booting again. A store with durable state can rebuild
		// here and emit a recover effect; the stub has no durable state.
		return nil

	default:
		return []Effect{{Kind: "reject", Node: event.Node, Op: event.Op, Reason: "unknown op"}}
	}
}
