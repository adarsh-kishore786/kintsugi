package store

func (c *Cluster) Put(key, value string) bool {
	return c.apply(key, value, false, 0) > 0
}

func (c *Cluster) Delete(key string) bool {
	return c.apply(key, "", true, 0) > 0
}

func (c *Cluster) Get(key string) (string, bool) {
	return c.read(key, 0)
}
