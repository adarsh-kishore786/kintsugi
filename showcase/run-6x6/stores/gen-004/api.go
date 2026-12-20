package store

func (c *Cluster) clientWrite(key, value string, deleted bool) bool {
	node := c.Nodes[0]
	node.seq++
	c.startWrite(0, -node.seq, key, value, deleted)
	return true
}

func (c *Cluster) Put(key, value string) bool {
	return c.clientWrite(key, value, false)
}

func (c *Cluster) Get(key string) (string, bool) {
	e, ok := c.Nodes[0].kv[key]
	if !ok || e.Deleted {
		return "", false
	}
	return e.Value, true
}

func (c *Cluster) Delete(key string) bool {
	return c.clientWrite(key, "", true)
}
