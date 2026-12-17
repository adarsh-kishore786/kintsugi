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

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

type result struct {
	Schedule  string   `json:"schedule"`
	Seed      int64    `json:"seed"`
	Pass      bool     `json:"pass"`
	Invariant string   `json:"invariant,omitempty"`
	Op        int      `json:"op,omitempty"`
	TraceLine int      `json:"traceLine,omitempty"`
	Detail    string   `json:"detail,omitempty"`
	Prefix    []string `json:"prefix,omitempty"`
}

func main() {
	schedulesFlag := flag.String("schedules", "", "comma-separated schedule files or directories")
	maxPrefix := flag.Int("max-prefix", 80, "maximum trace lines to include in a failing prefix")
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
		if err := enc.Encode(r); err != nil {
			fmt.Fprintln(os.Stderr, "eval:", err)
			os.Exit(2)
		}
	}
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
