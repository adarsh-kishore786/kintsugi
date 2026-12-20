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
	if version <= 0 {
		return []Effect{Reject{Node: node, Op: op, Reason: "quorum unavailable"}}
	}
	ackOp := op
	if ackOp <= 0 {
		ackOp = c.mintOp()
	}
	st := &opState{op: ackOp, node: node, key: key, version: version}
	if del {
		st.kind = "delete"
	} else {
		st.kind = "put"
	}
	c.ops[ackOp] = st
	if c.quorum() <= 1 {
		st.acked = true
	} else {
		n.pending[version] = &pending{
			op:      ackOp,
			version: version,
			need:    c.quorum(),
			acks:    map[int]bool{node: true},
		}
	}
	out := []Effect{Accept{Node: node, Op: op}}
	if st.acked {
		out = append(out, Ack{Node: node, Op: op})
	}
	return append(out, c.replicate(node, key, value, del, version)...)
}

func (c *Cluster) clientRead(node, op int, key string) []Effect {
	value, found := c.read(key, node)
	return []Effect{Read{Node: node, Op: op, Value: value, Found: found}}
}

func (c *Cluster) restart(node int) []Effect {
	n := c.node(node)
	if n == nil {
		return nil
	}
	state := make(map[string]string, len(n.data))
	for k, e := range n.data {
		state[k] = e.value
	}
	return []Effect{Recover{Node: node, State: state}}
}

func (c *Cluster) deliver(e DeliverEvent) []Effect {
	n := c.node(e.Node)
	if n == nil {
		return nil
	}
	switch e.Msg["type"] {
	case "replicate":
		return c.onReplicate(n, e)
	case "reply":
		return c.onReply(n, e)
	default:
		return nil
	}
}

func (c *Cluster) onReplicate(n *Node, e DeliverEvent) []Effect {
	version := c.msgInt(e.Msg, "version")
	key, _ := e.Msg["key"].(string)
	value, _ := e.Msg["value"].(string)
	del, _ := e.Msg["delete"].(bool)
	n.store(key, value, del, version)
	op := c.msgInt(e.Msg, "op")
	out := []Effect{Confirm{From: e.Node, To: e.From, Op: op}}
	if e.From == e.Node || e.From < 0 || e.From >= len(c.Nodes) {
		return out
	}
	msg := map[string]any{"type": "reply", "version": version, "op": op}
	return append(out, Send{From: e.Node, To: e.From, Msg: msg})
}

func (c *Cluster) onReply(n *Node, e DeliverEvent) []Effect {
	version := c.msgInt(e.Msg, "version")
	p, ok := n.pending[version]
	if !ok || p.acked {
		return nil
	}
	p.acks[e.From] = true
	if len(p.acks) < p.need {
		return nil
	}
	p.acked = true
	return []Effect{Ack{Node: n.ID, Op: p.op}}
}
