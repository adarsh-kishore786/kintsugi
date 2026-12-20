package store

type version struct {
	Clock int
	Node  int
}

func (v version) newerThan(other version) bool {
	if v.Clock != other.Clock {
		return v.Clock > other.Clock
	}
	return v.Node > other.Node
}

type entry struct {
	Value   string
	Deleted bool
	Ver     version
}

type pending struct {
	Op        int
	Key       string
	Value     string
	Deleted   bool
	Clock     int
	Seq       int
	Confirmed map[int]bool
}

type record struct {
	Sequence int
	Epoch    int
}

type Node struct {
	ID      int
	kv      map[string]entry
	pending []*pending
	durable []record
	clock   int
	seq     int
	staged  map[string]entry
	held    []int
	acked   map[int]bool
}

type Cluster struct {
	Nodes []*Node
}

func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{Nodes: make([]*Node, n)}
	for i := range c.Nodes {
		c.Nodes[i] = &Node{ID: i, kv: map[string]entry{}, staged: map[string]entry{}, acked: map[int]bool{}}
	}
	return c
}

func (n *Node) findPending(op int) *pending {
	for _, p := range n.pending {
		if p.Op == op {
			return p
		}
	}
	return nil
}

func (n *Node) dropPending(op int) {
	kept := make([]*pending, 0, len(n.pending))
	for _, p := range n.pending {
		if p.Op != op {
			kept = append(kept, p)
		}
	}
	n.pending = kept
}
