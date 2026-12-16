// Package store is the replicated key-value store under test.

// OWNERSHIP: this package is the only directory that repair agents may modify.

// The client-facing API below is a frozen contract — signatures never change, only their implementation.
// Get, Put and Delete

package store

// Node is one replica. Its fields are deliberately empty: agents add
// whatever state the protocol needs (data, log, term, votes...).
type Node struct {
	ID int
}

// Cluster is the replicated store. Nodes is exported read-only by
// convention: nothing outside this package mutates node state directly.
type Cluster struct {
	Nodes []*Node
	data  map[string]string
}

// New creates an n-node cluster.
func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{
		Nodes: make([]*Node, n),
		data:  make(map[string]string),
	}
	for i := range c.Nodes {
		c.Nodes[i] = &Node{ID: i}
	}
	return c
}
