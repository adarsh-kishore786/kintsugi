package store

// Step advances the store by one event and returns the effects it emitted.
// The simulator owns physical facts and event delivery; the store owns
// every decision here.
func (c *Cluster) Step(event Event) []Effect {
	switch event := event.(type) {
	case PutEvent:
		if c.Put(event.Key, event.Value) {
			return []Effect{
				Accept{Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{Reject{Node: event.Node, Op: event.Op, Reason: "refused"}}

	case GetEvent:
		value, found := c.Get(event.Key)
		return []Effect{Read{
			Node:  event.Node,
			Op:    event.Op,
			Value: value,
			Found: found,
		}}

	case DeleteEvent:
		if c.Delete(event.Key) {
			return []Effect{
				Accept{Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{Reject{Node: event.Node, Op: event.Op, Reason: "refused"}}

	case RestartEvent:
		// The node is booting again. A store with durable state can rebuild
		// here and emit a recover effect; the stub has no durable state.
		return nil

	case DeliverEvent:
		return []Effect{Reject{Node: event.Node, Op: event.Op, Reason: "unknown op"}}

	default:
		return nil
	}
}
