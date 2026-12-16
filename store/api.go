package store

// Put stores key=value and reports whether the write was acknowledged.
func (c *Cluster) Put(key, value string) bool { return false }

// Get returns the value for key and whether it was found.
func (c *Cluster) Get(key string) (string, bool) { return "", false }

// Delete removes key and reports whether the delete was acknowledged.
func (c *Cluster) Delete(key string) bool { return false }
