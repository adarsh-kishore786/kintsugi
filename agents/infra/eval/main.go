// Command eval is the harness's evaluator: it runs a set of schedules
// against the store in this module and prints one JSON verdict per line.
//
// The harness copies this program (plus sim/, store/, tools/verify and
// tools/attack) into a temp directory, applies a candidate patch there,
// and runs it. Verdicts come from the real infra checker (tools/verify).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/fingerprint"
	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

type result struct {
	Schedule      string   `json:"schedule"`
	Seed          int64    `json:"seed"`
	Pass          bool     `json:"pass"`
	Invariant     string   `json:"invariant,omitempty"`
	Op            int      `json:"op,omitempty"`
	TraceLine     int      `json:"traceLine,omitempty"`
	Detail        string   `json:"detail,omitempty"`
	Prefix        []string `json:"prefix,omitempty"`
	Trace         []string `json:"trace,omitempty"`
	Truncated     bool     `json:"truncated,omitempty"`
	Atoms         []string `json:"atoms,omitempty"`
	Metrics       metrics  `json:"metrics,omitempty"`
	MinimizedJSON string   `json:"minimizedJson,omitempty"`

	Linearizable          bool   `json:"linearizable"`
	LinearizabilityDetail string `json:"linearizabilityDetail,omitempty"`
}

// slaTicks is the commit-latency SLA used for throughput-at-SLA. It must
// match tools.CommitLatencyCapTicks (duplicated to keep the eval temp
// copy free of the harness tools package).
const slaTicks = 400

// metrics are the performance measurements for one schedule run.
type metrics struct {
	Sends            int     `json:"sends"`
	CommittedWrite   int     `json:"committedWrites"`
	Reads            int     `json:"reads"`
	DurableWrites    int     `json:"durableWrites,omitempty"`
	SlaCommitted     int     `json:"slaCommitted,omitempty"`
	ActiveTicks      int64   `json:"activeTicks,omitempty"`
	MsgsPerWrite     float64 `json:"msgsPerWrite,omitempty"`
	DurableAmp       float64 `json:"durableAmp,omitempty"`
	ReadAmp          float64 `json:"readAmp,omitempty"`
	ThroughputAtSla  float64 `json:"throughputAtSla,omitempty"`
	TicksToCommit    int64   `json:"ticksToCommitP95,omitempty"`
	TicksToCommitP50 int64   `json:"ticksToCommitP50,omitempty"`
	TicksToCommitP99 int64   `json:"ticksToCommitP99,omitempty"`
	TicksToRead      int64   `json:"ticksToReadP95,omitempty"`
	TicksToReadP50   int64   `json:"ticksToReadP50,omitempty"`
	TicksToReadP99   int64   `json:"ticksToReadP99,omitempty"`
	RecoveryTicksP95 int64   `json:"recoveryTicksP95,omitempty"`
	RecoveryTicksMax int64   `json:"recoveryTicksMax,omitempty"`
}

func main() {
	schedulesFlag := flag.String("schedules", "", "comma-separated schedule files or directories")
	maxPrefix := flag.Int("max-prefix", 80, "maximum trace lines to include in a failing prefix")
	maxTrace := flag.Int("max-trace", 300, "maximum trace lines to include in trace")
	minimize := flag.Bool("minimize", true, "delta-debug failing schedules (keep a smaller failing schedule)")
	flag.Parse()

	paths, err := expand(*schedulesFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "eval:", err)
		os.Exit(2)
	}
	if len(paths) == 0 {
		fmt.Fprintln(os.Stderr, "eval: no schedules")
		os.Exit(2)
	}

	enc := json.NewEncoder(os.Stdout)
	for _, path := range paths {
		sched, err := sim.LoadSchedule(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "eval: %s: %v\n", path, err)
			os.Exit(2)
		}
		res, err := verify.Run(sched)
		if err != nil {
			fmt.Fprintf(os.Stderr, "eval: %s: %v\n", path, err)
			os.Exit(2)
		}
		v := res.Verdict
		r := result{
			Schedule:  filepath.Base(path),
			Seed:      sched.Seed,
			Pass:      v.Pass,
			Invariant: v.Invariant,
			Op:        v.Op,
			TraceLine: v.TraceLine,
			Detail:    v.Detail,
			Truncated: res.Truncated,
			Atoms:     fingerprint.Atoms(sched, res.Trace),
			Metrics:   scheduleMetrics(sched, res.Trace),
		}
		r.Linearizable, r.LinearizabilityDetail = checkLinearizable(sched, res.Trace)
		traceEnd := len(res.Trace)
		if traceEnd > *maxTrace {
			traceEnd = *maxTrace
		}
		for i := 0; i < traceEnd; i++ {
			b, err := json.Marshal(res.Trace[i])
			if err != nil {
				fmt.Fprintln(os.Stderr, "eval:", err)
				os.Exit(2)
			}
			r.Trace = append(r.Trace, string(b))
		}
		if !v.Pass {
			end := v.TraceLine
			if end <= 0 || end > len(res.Trace) {
				end = len(res.Trace)
			}
			if end > *maxPrefix {
				end = *maxPrefix
			}
			for i := 0; i < end; i++ {
				b, err := json.Marshal(res.Trace[i])
				if err != nil {
					fmt.Fprintln(os.Stderr, "eval:", err)
					os.Exit(2)
				}
				r.Prefix = append(r.Prefix, string(b))
			}
		}
		if !v.Pass && *minimize {
			min := ddminSchedule(sched, v.Invariant)
			if raw, err := json.Marshal(min); err == nil && len(min.Events) < len(sched.Events) {
				r.MinimizedJSON = string(raw)
			}
		}
		if err := enc.Encode(r); err != nil {
			fmt.Fprintln(os.Stderr, "eval:", err)
			os.Exit(2)
		}
	}
}

// scheduleMetrics computes throughput/latency/amplification measurements
// for one schedule run from the schedule ops and the trace:
//   - sends, committed writes, reads; msgs/write, durable-write amp,
//     read amp (sends per read)
//   - ticks-to-commit and ticks-to-read p50/p95/p99 (op start to ack/read)
//   - throughput-at-SLA: committed writes within slaTicks / active ticks
//   - recovery ticks (RTO analogue): restart to first effect by that node
func scheduleMetrics(sched sim.Schedule, trace verify.Trace) metrics {
	opAt := map[int]int64{}
	writeOp := map[int]bool{}
	readOp := map[int]bool{}
	var firstOpAt, lastAt int64
	haveOp := false
	for _, ev := range sched.Events {
		if ev.Op != nil {
			opAt[ev.Op.ID] = ev.At
			if ev.Op.Kind == "put" || ev.Op.Kind == "delete" {
				writeOp[ev.Op.ID] = true
			}
			if ev.Op.Kind == "get" {
				readOp[ev.Op.ID] = true
			}
			if !haveOp || ev.At < firstOpAt {
				firstOpAt = ev.At
			}
			haveOp = true
		}
		if ev.At > lastAt {
			lastAt = ev.At
		}
	}
	var sends, durable, committed, reads, slaCommitted int
	var commitLat, readLat []int64
	var restarts []struct {
		node int
		at   int64
	}
	for _, e := range trace {
		if e.At > lastAt {
			lastAt = e.At
		}
		switch e.Kind {
		case "send":
			sends++
		case "durable-write":
			durable++
		case "restart":
			if e.Node != nil {
				restarts = append(restarts, struct {
					node int
					at   int64
				}{*e.Node, e.At})
			}
		case "ack":
			if e.Op != nil && writeOp[*e.Op] {
				committed++
				if at, ok := opAt[*e.Op]; ok && e.At >= at {
					d := e.At - at
					commitLat = append(commitLat, d)
					if d <= slaTicks {
						slaCommitted++
					}
				}
			}
		case "read":
			if e.Op != nil && readOp[*e.Op] {
				reads++
				if at, ok := opAt[*e.Op]; ok && e.At >= at {
					readLat = append(readLat, e.At-at)
				}
			}
		}
	}
	active := lastAt - firstOpAt
	if active <= 0 {
		active = 1
	}
	m := metrics{
		Sends:           sends,
		CommittedWrite:  committed,
		Reads:           reads,
		DurableWrites:   durable,
		SlaCommitted:    slaCommitted,
		ActiveTicks:     active,
		ThroughputAtSla: float64(slaCommitted) / float64(active),
	}
	if committed > 0 {
		m.MsgsPerWrite = float64(sends) / float64(committed)
		m.DurableAmp = float64(durable) / float64(committed)
	}
	if reads > 0 {
		m.ReadAmp = float64(sends) / float64(reads)
	}
	sort.Slice(commitLat, func(i, j int) bool { return commitLat[i] < commitLat[j] })
	sort.Slice(readLat, func(i, j int) bool { return readLat[i] < readLat[j] })
	m.TicksToCommitP50 = pctl(commitLat, 50)
	m.TicksToCommit = pctl(commitLat, 95)
	m.TicksToCommitP99 = pctl(commitLat, 99)
	m.TicksToReadP50 = pctl(readLat, 50)
	m.TicksToRead = pctl(readLat, 95)
	m.TicksToReadP99 = pctl(readLat, 99)
	// Recovery time: restart to the first effect emitted by that node.
	var recovery []int64
	for _, rs := range restarts {
		recovered := false
		for _, e := range trace {
			if e.At < rs.at || e.Node == nil || *e.Node != rs.node {
				continue
			}
			switch e.Kind {
			case "accept", "ack", "read", "durable-write", "recover":
				recovery = append(recovery, e.At-rs.at)
				recovered = true
			}
			if recovered {
				break
			}
		}
		if !recovered {
			recovery = append(recovery, lastAt-rs.at)
		}
	}
	sort.Slice(recovery, func(i, j int) bool { return recovery[i] < recovery[j] })
	m.RecoveryTicksP95 = pctl(recovery, 95)
	if len(recovery) > 0 {
		m.RecoveryTicksMax = recovery[len(recovery)-1]
	}
	return m
}

// pctl returns the given percentile of a sorted slice (0 if empty).
func pctl(sorted []int64, p int) int64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := (len(sorted)*p + 99) / 100
	if idx > 0 {
		idx--
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func expand(flagValue string) ([]string, error) {
	var paths []string
	for _, part := range strings.Split(flagValue, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		info, err := os.Stat(part)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			paths = append(paths, part)
			continue
		}
		entries, err := os.ReadDir(part)
		if err != nil {
			return nil, err
		}
		var dirPaths []string
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			dirPaths = append(dirPaths, filepath.Join(part, e.Name()))
		}
		sort.Strings(dirPaths)
		paths = append(paths, dirPaths...)
	}
	return paths, nil
}

// ddminSchedule shrinks a failing schedule by removing event chunks while
// the verdict still fails with the same invariant. In-process, deterministic.
func ddminSchedule(sched sim.Schedule, targetInv string) sim.Schedule {
	events := append([]sim.Event(nil), sched.Events...)
	evals := 0
	const maxEvals = 400
	stillFails := func(evs []sim.Event) bool {
		if len(evs) == 0 || evals >= maxEvals {
			return false
		}
		evals++
		cand := sched
		cand.Events = evs
		res, err := verify.Run(cand)
		if err != nil {
			return false
		}
		return !res.Verdict.Pass && (targetInv == "" || res.Verdict.Invariant == targetInv)
	}
	n := 2
	for len(events) >= 2 && evals < maxEvals {
		if n > len(events) {
			n = len(events)
		}
		chunk := (len(events) + n - 1) / n
		if chunk < 1 {
			chunk = 1
		}
		reduced := false
		for start := 0; start < len(events); start += chunk {
			end := start + chunk
			if end > len(events) {
				end = len(events)
			}
			cand := append([]sim.Event{}, events[:start]...)
			cand = append(cand, events[end:]...)
			if stillFails(cand) {
				events = cand
				n = maxInt(n-1, 2)
				reduced = true
				break
			}
		}
		if !reduced {
			if n >= len(events) {
				break
			}
			n = minInt(2*n, len(events))
		}
	}
	out := sched
	out.Events = events
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
