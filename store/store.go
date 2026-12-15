// Package store is the replicated key-value store under test.
//
// OWNERSHIP: this package is the only directory that
// repair agents may modify. The client-facing API below is a frozen
// contract — signatures never change, only their implementation.
//
// v0 is the synchronous baseline: a write applies to every replica at
// once, so the cluster is trivially consistent. It exists to be broken.
// When the simulator arrives, all protocol decisions (when to
// acknowledge, who to send to, what a received message means, how a
// read is routed, how a restart recovers) belong HERE, as
// step(state, event) -> (state, effects) — never in the simulator.
package store

// Node is one replica. Internal helper: clients and the checker talk to
// the Cluster API; nodes have no way to see each other.
type Node struct {
	ID   int
	Data map[string]string
}

func newNode(id int) *Node {
	return &Node{ID: id, Data: make(map[string]string)}
}

// put, get, del are strictly local, single-node operations.

func (n *Node) put(key, value string) { n.Data[key] = value }

func (n *Node) get(key string) (string, bool) {
	v, ok := n.Data[key]
	return v, ok
}

func (n *Node) del(key string) { delete(n.Data, key) }

// Cluster is the replicated store. Nodes is exported read-only by
// convention: nothing outside this package mutates node state directly.
type Cluster struct {
	Nodes []*Node
}

// New creates an n-node cluster.
func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{Nodes: make([]*Node, n)}
	for i := range c.Nodes {
		c.Nodes[i] = newNode(i)
	}
	return c
}

// Node returns replica i, for tests and (later) the simulator driver.
func (c *Cluster) Node(i int) *Node { return c.Nodes[i] }

// Put stores key=value and reports whether the write was acknowledged.
//
// v0: applies to every replica synchronously. This is the synchronous
// fiction — real replication is asynchronous, and every interesting bug
// lives in that gap. The return value will become load-bearing once
// acknowledgment requires a quorum.
func (c *Cluster) Put(key, value string) bool {
	for _, n := range c.Nodes {
		n.put(key, value)
	}
	return true
}

// Get returns the value for key and whether it was found.
//
// v0: all replicas are identical, so any node answers. Once replication
// becomes asynchronous, "which node answers, and is its answer safe to
// serve" is a protocol decision — and a classic bug site.
func (c *Cluster) Get(key string) (string, bool) {
	return c.Nodes[0].get(key)
}

// Delete removes key and reports whether the delete was acknowledged.
// Deleting a missing key is a no-op, like a map delete.
func (c *Cluster) Delete(key string) bool {
	for _, n := range c.Nodes {
		n.del(key)
	}
	return true
}
