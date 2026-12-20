package store

func (c *Cluster) peersOf(n int) []int {
	peers := make([]int, 0, len(c.Nodes))
	for i := range c.Nodes {
		if i != n {
			peers = append(peers, i)
		}
	}
	return peers
}

func intOf(msg map[string]any, key string) int {
	switch v := msg[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

func strOf(msg map[string]any, key string) string {
	if v, ok := msg[key].(string); ok {
		return v
	}
	return ""
}

func boolOf(msg map[string]any, key string) bool {
	if v, ok := msg[key].(bool); ok {
		return v
	}
	return false
}

func (c *Cluster) coordinator() *Node {
	return c.Nodes[0]
}

func (c *Cluster) startWrite(n, op int, key, value string, deleted bool) []Effect {
	co := c.coordinator()
	co.clock++
	co.seq++
	p := &pending{
		Op:        op,
		Key:       key,
		Value:     value,
		Deleted:   deleted,
		Clock:     co.clock,
		Seq:       co.seq,
		Confirmed: map[int]bool{co.ID: true},
	}
	co.pending = append(co.pending, p)
	effects := []Effect{Accept{Node: n, Op: op}}
	effects = append(effects, c.sendPrepare(co.ID, p)...)
	effects = append(effects, c.resendPending(co.ID, op)...)
	effects = append(effects, c.tryAck(co.ID, p)...)
	return effects
}

func (c *Cluster) sendPrepare(n int, p *pending) []Effect {
	effects := make([]Effect, 0, len(c.Nodes))
	for _, peer := range c.peersOf(n) {
		effects = append(effects, Send{From: n, To: peer, Msg: map[string]any{
			"type":     "prepare",
			"op":       p.Op,
			"key":      p.Key,
			"value":    p.Value,
			"deleted":  p.Deleted,
			"clock":    p.Clock,
			"from":     n,
			"origin":   n,
			"originOp": p.Op,
		}})
	}
	return effects
}

func (c *Cluster) resendPending(n, skipOp int) []Effect {
	var effects []Effect
	for _, other := range c.Nodes[n].pending {
		if other.Op == skipOp {
			continue
		}
		effects = append(effects, c.sendPrepare(n, other)...)
	}
	return effects
}

func (c *Cluster) tryAck(n int, p *pending) []Effect {
	if len(p.Confirmed) < len(c.Nodes) {
		return nil
	}
	return c.commit(n, p)
}

func (c *Cluster) commit(n int, p *pending) []Effect {
	node := c.Nodes[n]
	node.dropPending(p.Op)
	node.acked[p.Op] = true
	node.kv[p.Key] = entry{Value: p.Value, Deleted: p.Deleted, Ver: version{Clock: p.Clock, Node: n}}
	rec := record{Sequence: p.Seq, Epoch: n}
	node.durable = append(node.durable, rec)
	effects := []Effect{DurableWrite{Node: n, Sequence: rec.Sequence, Epoch: rec.Epoch}}
	effects = append(effects, c.flushHeld(n)...)
	effects = append(effects, Ack{Node: n, Op: p.Op})
	return effects
}

func (c *Cluster) flushHeld(n int) []Effect {
	node := c.Nodes[n]
	var effects []Effect
	kept := make([]int, 0, len(node.held))
	for _, op := range node.held {
		if node.acked[op] {
			effects = append(effects, Ack{Node: n, Op: op})
		} else {
			kept = append(kept, op)
		}
	}
	node.held = kept
	return effects
}

func (c *Cluster) read(n, op int, key string) []Effect {
	e, ok := c.coordinator().kv[key]
	found := ok && !e.Deleted
	value := ""
	if found {
		value = e.Value
	}
	return []Effect{Read{Node: n, Op: op, Value: value, Found: found}}
}

func (c *Cluster) recoverNode(n int) []Effect {
	state := make([]map[string]any, 0, len(c.Nodes[n].durable))
	for _, r := range c.Nodes[n].durable {
		state = append(state, map[string]any{"sequence": r.Sequence, "epoch": r.Epoch})
	}
	return []Effect{Recover{Node: n, State: state}}
}

func (c *Cluster) deliver(ev DeliverEvent) []Effect {
	switch strOf(ev.Msg, "type") {
	case "prepare":
		return c.onPrepare(ev)
	case "confirm":
		return c.onConfirm(ev)
	}
	return nil
}

func shouldApply(node *Node, key string, ver version) bool {
	cur, ok := node.kv[key]
	if !ok {
		return true
	}
	return ver.newerThan(cur.Ver)
}

func (c *Cluster) onPrepare(ev DeliverEvent) []Effect {
	node := c.Nodes[ev.Node]
	key := strOf(ev.Msg, "key")
	ver := version{Clock: intOf(ev.Msg, "clock"), Node: intOf(ev.Msg, "origin")}
	if ver.Clock > node.clock {
		node.clock = ver.Clock
	}
	node.staged[key] = entry{Value: strOf(ev.Msg, "value"), Deleted: boolOf(ev.Msg, "deleted"), Ver: ver}
	return []Effect{c.confirmFor(ev, key)}
}

func (c *Cluster) confirmFor(ev DeliverEvent, key string) Send {
	return Send{From: ev.Node, To: intOf(ev.Msg, "from"), Msg: map[string]any{
		"type":     "confirm",
		"op":       intOf(ev.Msg, "originOp"),
		"key":      key,
		"origin":   intOf(ev.Msg, "origin"),
		"originOp": intOf(ev.Msg, "originOp"),
	}}
}

func (c *Cluster) onConfirm(ev DeliverEvent) []Effect {
	n := ev.Node
	op := ev.Op
	if op == 0 {
		op = intOf(ev.Msg, "originOp")
	}
	p := c.Nodes[n].findPending(op)
	if p == nil {
		return nil
	}
	p.Confirmed[ev.From] = true
	return c.tryAck(n, p)
}
