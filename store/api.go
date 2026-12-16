package store

// Put stores key=value and reports whether the write was acknowledged.
func (c *Cluster) Put(key, value string) bool {
	if c.data == nil {
		c.data = make(map[string]string)
	}
	c.data[key] = value
	return true
}

// Get returns the value for key and whether it was found.
func (c *Cluster) Get(key string) (string, bool) {
	if c.data == nil {
		return "", false
	}
	value, found := c.data[key]
	return value, found
}

// Delete removes key and reports whether the delete was acknowledged.
func (c *Cluster) Delete(key string) bool {
	if c.data != nil {
		delete(c.data, key)
	}
	return true
}
