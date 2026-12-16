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
}

// New creates an n-node cluster.
func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{Nodes: make([]*Node, n)}
	for i := range c.Nodes {
		c.Nodes[i] = &Node{ID: i}
	}
	return c
}

// Put stores key=value and reports whether the write was acknowledged.
func (c *Cluster) Put(key, value string) bool { return false }

// Get returns the value for key and whether it was found.
func (c *Cluster) Get(key string) (string, bool) { return "", false }

// Delete removes key and reports whether the delete was acknowledged.
func (c *Cluster) Delete(key string) bool { return false }

// Event is one input to the store state machine.
type Event struct {
	Kind   string // put, get, delete (later: deliver, crash, restart, ...)
	Node   int    // node the event is addressed to
	Op     int    // client operation id
	Client int    // client session id
	Key    string
	Value  string
	From   int
	To     int
	Msg    map[string]any
}

// Effect is one decision emitted by the store for the simulator to record.
type Effect struct {
	Kind    string
	Node    int
	Op      int
	Reason  string
	From    int
	To      int
	Msg     map[string]any
	Value   string
	Found   bool
	Term    int
	Granted bool
	Index   int
	State   any
}

// Step advances the store by one event and returns the effects it emitted.
// The simulator owns physical facts and event delivery; the store owns
// every decision here. 
func (c *Cluster) Step(event Event) []Effect {
	switch event.Kind {
	case "put":
		if c.Put(event.Key, event.Value) {
			return []Effect{
				{Kind: "accept", Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{{Kind: "reject", Node: event.Node, Op: event.Op, Reason: "refused"}}

	case "get":
		value, found := c.Get(event.Key)
		return []Effect{{
			Kind:  "read",
			Node:  event.Node,
			Op:    event.Op,
			Value: value,
			Found: found,
		}}

	case "delete":
		if c.Delete(event.Key) {
			return []Effect{
				{Kind: "accept", Node: event.Node, Op: event.Op},
			}
		}
		return []Effect{{Kind: "reject", Node: event.Node, Op: event.Op, Reason: "refused"}}

	default:
		return []Effect{{Kind: "reject", Node: event.Node, Op: event.Op, Reason: "unknown op"}}
	}
}
