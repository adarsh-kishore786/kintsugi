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
}

// metrics are the efficiency measurements for one schedule run.
type metrics struct {
	Sends          int     `json:"sends"`
	CommittedWrite int     `json:"committedWrites"`
	MsgsPerWrite   float64 `json:"msgsPerWrite,omitempty"`
	TicksToCommit  int64   `json:"ticksToCommitP95,omitempty"`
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

// scheduleMetrics computes sends, committed writes, messages per
// committed write, and the p95 tick latency from op to ack.
func scheduleMetrics(sched sim.Schedule, trace verify.Trace) metrics {
	opAt := map[int]int64{}
	writeOp := map[int]bool{}
	for _, ev := range sched.Events {
		if ev.Op != nil {
			opAt[ev.Op.ID] = ev.At
			if ev.Op.Kind == "put" || ev.Op.Kind == "delete" {
				writeOp[ev.Op.ID] = true
			}
		}
	}
	var sends int
	committed := 0
	var latencies []int64
	for _, e := range trace {
		switch e.Kind {
		case "send":
			sends++
		case "ack":
			if e.Op != nil && writeOp[*e.Op] {
				committed++
				if at, ok := opAt[*e.Op]; ok && e.At >= at {
					latencies = append(latencies, e.At-at)
				}
			}
		}
	}
	m := metrics{Sends: sends, CommittedWrite: committed}
	if committed > 0 {
		m.MsgsPerWrite = float64(sends) / float64(committed)
	}
	if len(latencies) > 0 {
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		idx := len(latencies) * 95 / 100
		if idx >= len(latencies) {
			idx = len(latencies) - 1
		}
		m.TicksToCommit = latencies[idx]
	}
	return m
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
