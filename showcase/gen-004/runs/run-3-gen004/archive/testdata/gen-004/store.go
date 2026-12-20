package store

type entry struct {
	value   string
	version int
	deleted bool
}

type opState struct {
	op      int
	node    int
	key     string
	value   string
	version int
	del     bool
	acked   bool
}

type Node struct {
	ID   int
	data map[string]entry
}

type Cluster struct {
	Nodes  []*Node
	ops    map[int]*opState
	acked  map[string]entry
	seq    int
	nextOp int
}

func New(n int) *Cluster {
	if n < 1 {
		n = 1
	}
	c := &Cluster{Nodes: make([]*Node, n), ops: map[int]*opState{}, acked: map[string]entry{}}
	for i := range c.Nodes {
		c.Nodes[i] = &Node{ID: i, data: map[string]entry{}}
	}
	return c
}
