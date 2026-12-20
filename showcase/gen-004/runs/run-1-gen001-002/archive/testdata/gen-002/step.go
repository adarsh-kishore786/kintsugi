package store

func (c *Cluster) Step(event Event) []Effect {
	switch e := event.(type) {
	case PutEvent:
		return c.clientWrite(e.Node, e.Op, e.Key, e.Value, false)
	case DeleteEvent:
		return c.clientWrite(e.Node, e.Op, e.Key, "", true)
	case GetEvent:
		return c.clientRead(e.Node, e.Op, e.Key)
	case RestartEvent:
		return c.restart(e.Node)
	case DeliverEvent:
		return c.deliver(e)
	default:
		return nil
	}
}

func (c *Cluster) clientWrite(node, op int, key, value string, del bool) []Effect {
	n := c.node(node)
	if n == nil {
		return []Effect{Reject{Node: node, Op: op, Reason: "unknown node"}}
	}
	version := c.apply(key, value, del, node)
	ackOp := op
	if ackOp <= 0 {
		ackOp = c.mintOp()
	}
	c.ops[ackOp] = &opState{op: ackOp, node: node, key: key, value: value, version: version, del: del}
	out := []Effect{Accept{Node: node, Op: op}}
	if len(c.Nodes) < 2 {
		c.settled(ackOp)
		out = append(out, Ack{Node: node, Op: ackOp})
	}
	return append(out, c.replicate(node, key, value, del, version)...)
}

func (c *Cluster) settled(op int) {
	st := c.ops[op]
	if st == nil || st.acked {
		return
	}
	st.acked = true
	c.acked[st.key] = entry{value: st.value, version: st.version, deleted: st.del}
}

func (c *Cluster) clientRead(node, op int, key string) []Effect {
	value, found := c.read(key)
	return []Effect{Read{Node: node, Op: op, Value: value, Found: found}}
}

func (c *Cluster) restart(node int) []Effect {
	n := c.node(node)
	if n == nil {
		return nil
	}
	state := make(map[string]string, len(n.data))
	for k, e := range n.data {
		if e.deleted {
			continue
		}
		state[k] = e.value
	}
	return []Effect{Recover{Node: node, State: state}}
}

func (c *Cluster) deliver(e DeliverEvent) []Effect {
	n := c.node(e.Node)
	if n == nil {
		return nil
	}
	if e.Msg["type"] == "replicate" {
		return c.onReplicate(n, e)
	}
	return nil
}

func (c *Cluster) onReplicate(n *Node, e DeliverEvent) []Effect {
	version := c.msgInt(e.Msg, "version")
	key, _ := e.Msg["key"].(string)
	value, _ := e.Msg["value"].(string)
	del, _ := e.Msg["delete"].(bool)
	n.store(key, value, del, version)
	op := c.msgInt(e.Msg, "op")
	out := []Effect{Confirm{From: e.Node, To: e.From, Op: op}}
	st := c.ops[op]
	if st == nil || st.acked || st.node == e.Node {
		return out
	}
	c.settled(op)
	return append(out, Ack{Node: st.node, Op: st.op})
}
