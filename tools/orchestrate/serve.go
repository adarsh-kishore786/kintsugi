package orchestrate

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"sort"
	"time"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

// Stats is the dashboard counter payload.
type Stats struct {
	Total   int    `json:"total"`
	Passed  int    `json:"passed"`
	Failed  int    `json:"failed"`
	Updated string `json:"updated"`
}

// ServeResult is the read-only results payload.
type ServeResult struct {
	Stats   Stats             `json:"stats"`
	Results []ScheduleOutcome `json:"results"`
}

// ComputeStats folds the train suite into dashboard counters, preferring
// stored runs/<schedule>/<store-hash> artifacts over in-memory reruns.
// Updated is telemetry, never identity-bearing.
func ComputeStats(root string) (ServeResult, error) {
	dir, err := suiteDir(root, "train")
	if err != nil {
		// A missing train suite is an empty dashboard, not a server error.
		now := time.Now().UTC().Format(time.RFC3339)
		return ServeResult{Stats: Stats{Total: 0, Passed: 0, Failed: 0, Updated: now}, Results: []ScheduleOutcome{}}, nil
	}
	paths, err := scheduleFiles(dir)
	if err != nil {
		return ServeResult{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	stats := Stats{Total: len(paths), Updated: now}
	results := make([]ScheduleOutcome, 0, len(paths))
	for _, path := range paths {
		s, err := sim.LoadSchedule(path)
		if err != nil {
			return ServeResult{}, err
		}
		run, _, _, err := runForFeedback(root, s)
		if err != nil {
			return ServeResult{}, err
		}
		if run.Verdict.Pass {
			stats.Passed++
		} else {
			stats.Failed++
		}
		line := run.Verdict.TraceLine
		if !run.Verdict.Pass && (line <= 0 || line > len(run.Trace)) {
			line = len(run.Trace)
		}
		results = append(results, ScheduleOutcome{
			Schedule:    filepath.Base(path),
			Pass:        run.Verdict.Pass,
			Invariant:   run.Verdict.Invariant,
			Op:          run.Verdict.Op,
			TraceLine:   run.Verdict.TraceLine,
			Detail:      run.Verdict.Detail,
			Truncated:   run.Truncated,
			PrefixShape: prefixShape(run.Trace, line),
		})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Schedule < results[j].Schedule })
	return ServeResult{Stats: stats, Results: results}, nil
}

// newServeHandler builds the read-only dashboard routes. It never writes.
func newServeHandler(root string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "kintsugi orchestrate serve (read-only)")
	})
	mux.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		res, err := ComputeStats(root)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res.Stats)
	})
	mux.HandleFunc("/api/results", func(w http.ResponseWriter, r *http.Request) {
		res, err := ComputeStats(root)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	})
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		send := func() bool {
			res, err := ComputeStats(root)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return false
			}
			raw, err := json.Marshal(res.Stats)
			if err != nil {
				return false
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", raw); err != nil {
				return false
			}
			flusher.Flush()
			return true
		}
		if !send() {
			return
		}
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				if !send() {
					return
				}
			}
		}
	})
	return mux
}

// Serve starts the read-only dashboard endpoint. It never writes anything.
func Serve(root string, port int, stdout io.Writer, jsonOut bool) error {
	if root == "" {
		root = "."
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	return serveOnListener(ln, root, stdout, jsonOut)
}

// serveOnListener serves the dashboard on an existing listener. It is the
// seam for tests and embedded deployments.
func serveOnListener(ln net.Listener, root string, stdout io.Writer, jsonOut bool) error {
	addr := ln.Addr().String()
	if jsonOut {
		fmt.Fprintf(stdout, "{\"url\":\"%s\",\"port\":%d}\n", "http://"+addr, ln.Addr().(*net.TCPAddr).Port)
	} else {
		fmt.Fprintf(stdout, "kintsugi orchestrate serve: %s (read-only)\n", "http://"+addr)
	}
	return http.Serve(ln, newServeHandler(root))
}
