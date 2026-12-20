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

func (c *Cluster) startWrite(n, op int, key, value string, deleted bool) []Effect {
	node := c.Nodes[n]
	node.clock++
	p := &pending{
		Op:        op,
		Key:       key,
		Value:     value,
		Deleted:   deleted,
		Clock:     node.clock,
		Confirmed: map[int]bool{n: true},
	}
	node.pending = append(node.pending, p)
	effects := []Effect{Accept{Node: n, Op: op}}
	effects = append(effects, c.publishLocal(n, p)...)
	effects = append(effects, c.sendPrepare(n, p)...)
	effects = append(effects, c.resendPending(n, op)...)
	effects = append(effects, c.tryAck(n, p)...)
	return effects
}

func (c *Cluster) publishLocal(n int, p *pending) []Effect {
	node := c.Nodes[n]
	ver := version{Clock: p.Clock, Node: n}
	if cur, ok := node.kv[p.Key]; ok && !ver.newerThan(cur.Ver) {
		p.Clock = cur.Ver.Clock + 1
		ver = version{Clock: p.Clock, Node: n}
	}
	if p.Clock > node.clock {
		node.clock = p.Clock
	}
	node.kv[p.Key] = entry{Value: p.Value, Deleted: p.Deleted, Ver: ver}
	return []Effect{DurableWrite{Node: n, Sequence: p.Clock, Epoch: p.Clock}}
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
	c.Nodes[n].dropPending(p.Op)
	return []Effect{Ack{Node: n, Op: p.Op}}
}

func (c *Cluster) read(n, op int, key string) []Effect {
	e, ok := c.Nodes[n].kv[key]
	found := ok && !e.Deleted
	value := ""
	if found {
		value = e.Value
	}
	return []Effect{Read{Node: n, Op: op, Value: value, Found: found}}
}

func (c *Cluster) recoverNode(n int) []Effect {
	return []Effect{Recover{Node: n, State: len(c.Nodes[n].kv)}}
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

func (c *Cluster) onPrepare(ev DeliverEvent) []Effect {
	n := ev.Node
	node := c.Nodes[n]
	key := strOf(ev.Msg, "key")
	from := intOf(ev.Msg, "from")
	origin := intOf(ev.Msg, "origin")
	originOp := intOf(ev.Msg, "originOp")
	clock := intOf(ev.Msg, "clock")
	ver := version{Clock: clock, Node: origin}
	var effects []Effect
	if cur, ok := node.kv[key]; ok && ver.newerThan(cur.Ver) {
		node.kv[key] = entry{Value: strOf(ev.Msg, "value"), Deleted: boolOf(ev.Msg, "deleted"), Ver: ver}
		if clock > node.clock {
			node.clock = clock
		}
		effects = append(effects, DurableWrite{Node: n, Sequence: clock, Epoch: clock})
	}
	effects = append(effects, Send{From: n, To: from, Msg: map[string]any{
		"type":     "confirm",
		"op":       originOp,
		"key":      key,
		"origin":   origin,
		"originOp": originOp,
	}})
	return effects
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
