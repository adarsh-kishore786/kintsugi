package store

type entry struct {
	value   string
	version int
}

type pending struct {
	op      int
	version int
	need    int
	acks    map[int]bool
	acked   bool
}

type opState struct {
	op      int
	node    int
	kind    string
	key     string
	version int
	acked   bool
}

type Node struct {
	ID      int
	data    map[string]entry
	version int
	pending map[int]*pending
}

type Cluster struct {
	Nodes  []*Node
	ops    map[int]*opState
	seq    int
	nextOp int
}

func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{Nodes: make([]*Node, n), ops: map[int]*opState{}}
	for i := range c.Nodes {
		c.Nodes[i] = &Node{
			ID:      i,
			data:    map[string]entry{},
			pending: map[int]*pending{},
		}
	}
	return c
}
