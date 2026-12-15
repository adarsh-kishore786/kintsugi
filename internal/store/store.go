package store

// Node is one replica. The store is deliberately small so the simulator can
// drive it as a pure state machine.
type Node struct {
	ID      int
	Alive   bool
	Primary bool
	Data    map[string]string
}

// Cluster is the set of replicas.
type Cluster struct {
	Nodes []*Node
}

func New(n int) *Cluster {
	c := &Cluster{}
	for i := 0; i < n; i++ {
		c.Nodes = append(c.Nodes, &Node{
			ID:      i,
			Alive:   true,
			Primary: i == 0,
			Data:    map[string]string{},
		})
	}
	return c
}

func (c *Cluster) Node(id int) *Node { return c.Nodes[id] }

func (c *Cluster) Primary() *Node { return c.Nodes[0] }

func (n *Node) Put(k, v string) { n.Data[k] = v }

func (n *Node) Get(k string) (string, bool) {
	v, ok := n.Data[k]
	return v, ok
}

// Read prefers the primary, then the first live replica.
func (c *Cluster) Read(k string) (value string, node int, ok bool) {
	if c.Nodes[0].Alive {
		v, found := c.Nodes[0].Get(k)
		return v, 0, found
	}
	for _, n := range c.Nodes {
		if n.Alive {
			v, found := n.Get(k)
			return v, n.ID, found
		}
	}
	return "", -1, false
}
