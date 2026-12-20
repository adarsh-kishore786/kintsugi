package store

func (c *Cluster) Step(event Event) []Effect {
	switch ev := event.(type) {
	case PutEvent:
		return c.startWrite(ev.Node, ev.Op, ev.Key, ev.Value, false)
	case DeleteEvent:
		return c.startWrite(ev.Node, ev.Op, ev.Key, "", true)
	case GetEvent:
		return c.read(ev.Node, ev.Op, ev.Key)
	case RestartEvent:
		return c.recoverNode(ev.Node)
	case DeliverEvent:
		return c.deliver(ev)
	default:
		return nil
	}
}
