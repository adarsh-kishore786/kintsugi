package store

func (c *Cluster) node(i int) *Node {
	if i < 0 || i >= len(c.Nodes) {
		return nil
	}
	return c.Nodes[i]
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
	cur, ok := n.data[key]
	if ok && version <= cur.version {
		return
	}
	n.data[key] = entry{value: value, version: version, deleted: del}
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

func (c *Cluster) read(key string) (string, bool) {
	e, ok := c.acked[key]
	if ok {
		return e.value, !e.deleted
	}
	return c.readStored(key)
}

func (c *Cluster) readStored(key string) (string, bool) {
	best, value, found := 0, "", false
	for _, n := range c.Nodes {
		e, ok := n.data[key]
		if !ok || e.version <= best {
			continue
		}
		best, value, found = e.version, e.value, !e.deleted
	}
	return value, found
}
