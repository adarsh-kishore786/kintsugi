package sim

import (
	"sort"

	"github.com/adarsh-kishore786/kintsugi/internal/check"
	"github.com/adarsh-kishore786/kintsugi/internal/model"
	"github.com/adarsh-kishore786/kintsugi/internal/store"
)

// ReplicationDelay is in virtual ticks.
const ReplicationDelay int64 = 5

type Result struct {
	Schedule model.Schedule
	Trace    []model.Entry
	Verdict  model.Verdict
}

type event struct {
	at    int64
	seq   int
	kind  string // op, replicate, fault
	op    model.Op
	fault model.Fault
	from  int
	to    int
	key   string
	value string
}

// Run executes one schedule deterministically. Same schedule and same code
// must produce a byte-identical trace.
func Run(s model.Schedule) Result {
	c := store.New(s.Nodes)

	blocked := make([][]bool, s.Nodes)
	for i := range blocked {
		blocked[i] = make([]bool, s.Nodes)
	}

	var queue []event
	seq := 0
	push := func(e event) {
		e.seq = seq
		seq++
		queue = append(queue, e)
	}

	for _, op := range s.Ops {
		push(event{at: op.At, kind: "op", op: op})
	}
	for _, f := range s.Faults {
		push(event{at: f.At, kind: "fault", fault: f})
	}

	var trace []model.Entry
	log := func(e model.Entry) { trace = append(trace, e) }

	for len(queue) > 0 {
		sort.SliceStable(queue, func(i, j int) bool {
			if queue[i].at != queue[j].at {
				return queue[i].at < queue[j].at
			}
			return queue[i].seq < queue[j].seq
		})
		e := queue[0]
		queue = queue[1:]

		switch e.kind {
		case "fault":
			f := e.fault
			switch f.Kind {
			case "crash":
				c.Node(f.Node).Alive = false
				log(model.Entry{At: e.at, Kind: "fault", Node: f.Node, Text: "crash"})
			case "restart":
				c.Node(f.Node).Alive = true
				log(model.Entry{At: e.at, Kind: "fault", Node: f.Node, Text: "restart"})
			case "partition":
				blocked[f.A][f.B] = true
				blocked[f.B][f.A] = true
				log(model.Entry{At: e.at, Kind: "fault", Node: f.A, Text: "partition"})
			case "heal":
				blocked[f.A][f.B] = false
				blocked[f.B][f.A] = false
				log(model.Entry{At: e.at, Kind: "fault", Node: f.A, Text: "heal"})
			}

		case "op":
			op := e.op
			switch op.Kind {
			case "put":
				p := c.Primary()
				if !p.Alive {
					log(model.Entry{At: e.at, Kind: "reject", OpID: op.ID, Key: op.Key, Text: "primary down"})
					continue
				}
				p.Put(op.Key, op.Value)

				// PLANTED BUG: acknowledge before a quorum has the write.
				// The repair loop is supposed to find and fix this.
				log(model.Entry{At: e.at, Kind: "ack", OpID: op.ID, Key: op.Key, Value: op.Value})

				for _, n := range c.Nodes {
					if n.ID == p.ID {
						continue
					}
					push(event{
						at:    e.at + ReplicationDelay,
						kind:  "replicate",
						from:  p.ID,
						to:    n.ID,
						key:   op.Key,
						value: op.Value,
						op:    op,
					})
				}

			case "get":
				v, node, ok := c.Read(op.Key)
				text := "miss"
				if ok {
					text = "hit"
				}
				log(model.Entry{At: e.at, Kind: "read", OpID: op.ID, Node: node, Key: op.Key, Value: v, Text: text})
			}

		case "replicate":
			if !c.Node(e.from).Alive {
				continue
			}
			if blocked[e.from][e.to] {
				continue
			}
			if !c.Node(e.to).Alive {
				continue
			}
			c.Node(e.to).Put(e.key, e.value)
			log(model.Entry{At: e.at, Kind: "replicate", From: e.from, To: e.to, Key: e.key, Value: e.value})
		}
	}

	return Result{Schedule: s, Trace: trace, Verdict: check.Check(trace)}
}
