package store

func (c *Cluster) node(i int) *Node {
	if i < 0 || i >= len(c.Nodes) {
		return nil
	}
	return c.Nodes[i]
}

func (c *Cluster) quorum() int {
	return len(c.Nodes)/2 + 1
}

func (c *Cluster) mintOp() int {
	c.nextOp--
	return c.nextOp
}

func (c *Cluster) msgInt(msg map[string]any, name string) int {
	switch v := msg[name].(type) {
	case int:
		return v
	case int64:
		return int(v)
	default:
		return 0
	}
}

func (n *Node) store(key, value string, del bool, version int) {
	if version <= n.version {
		return
	}
	n.version = version
	if del {
		delete(n.data, key)
		return
	}
	n.data[key] = entry{value: value, version: version}
}

func (c *Cluster) replicate(node int, key, value string, del bool, version int) []Effect {
	out := make([]Effect, 0, len(c.Nodes))
	op := c.currentOp(version)
	for _, peer := range c.Nodes {
		if peer.ID == node {
			continue
		}
		msg := map[string]any{
			"type":    "replicate",
			"key":     key,
			"value":   value,
			"delete":  del,
			"version": version,
			"op":      op,
		}
		out = append(out, Send{From: node, To: peer.ID, Msg: msg})
	}
	return out
}

func (c *Cluster) currentOp(version int) int {
	for op, st := range c.ops {
		if st.version == version {
			return op
		}
	}
	return 0
}

func (c *Cluster) apply(key, value string, del bool, node int) int {
	version := c.nextVersion()
	n := c.node(node)
	if n != nil {
		n.store(key, value, del, version)
	}
	return version
}

func (c *Cluster) nextVersion() int {
	c.seq++
	return c.seq
}

func (c *Cluster) read(key string, node int) (string, bool) {
	value, found := c.readMajority(key)
	if found {
		return value, true
	}
	return c.readLocal(key, node)
}

func (c *Cluster) readMajority(key string) (string, bool) {
	best, value := -1, ""
	for _, n := range c.Nodes {
		e, ok := n.data[key]
		if !ok || e.version <= best || c.durableCount(key, e.version) < c.quorum() {
			continue
		}
		best = e.version
		value = e.value
	}
	if best < 0 {
		return "", false
	}
	return value, true
}

func (c *Cluster) readLocal(key string, node int) (string, bool) {
	n := c.node(node)
	if n == nil {
		return "", false
	}
	e, ok := n.data[key]
	if !ok {
		return "", false
	}
	return e.value, true
}

func (c *Cluster) durableCount(key string, version int) int {
	count := 0
	for _, n := range c.Nodes {
		e, ok := n.data[key]
		if !ok || e.version != version {
			continue
		}
		count++
	}
	return count
}
