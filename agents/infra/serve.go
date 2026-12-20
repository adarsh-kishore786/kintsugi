package infra

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

//go:embed dashboard.html
var dashboardHTML string

type serveSummary struct {
	LatestSuite       string  `json:"latestSuite"`
	LatestBranch      string  `json:"latestBranch,omitempty"`
	Cycles            int     `json:"cycles"`
	AcceptedPatches   int     `json:"acceptedPatches"`
	AdmittedSchedules int     `json:"admittedSchedules"`
	ModelCalls        int     `json:"modelCalls"`
	ToolCalls         int     `json:"toolCalls"`
	TotalPromptTokens int     `json:"totalPromptTokens"`
	TotalCompTokens   int     `json:"totalCompletionTokens"`
	TotalCostUSD      float64 `json:"totalCostUsd"`
}

type serveState struct {
	UpdatedAt string          `json:"updatedAt"`
	Summary   serveSummary    `json:"summary"`
	Cycles    []cycleRecord   `json:"cycles"`
	Routing   []routingRow    `json:"routing"`
	Attempts  []attemptRecord `json:"attempts"`
}

// runServe serves the live visual dashboard: the embedded page plus a
// read-only /api/state endpoint over the results directory.
func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	root := fs.String("root", ".", "repo root")
	resultsDir := fs.String("results", "", "results dir (default <root>/agents/results)")
	port := fs.Int("port", 8787, "listen port")
	_ = fs.Parse(args)

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if *resultsDir == "" {
		*resultsDir = filepath.Join(absRoot, "agents", "results")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(dashboardHTML))
	})
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		state, err := buildServeState(*resultsDir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(state)
	})

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	fmt.Printf("kintsugi dashboard: http://%s/ (results: %s)\n", addr, *resultsDir)
	return http.ListenAndServe(addr, mux)
}

func buildServeState(resultsDir string) (serveState, error) {
	data, err := loadReportData(resultsDir)
	if err != nil {
		return serveState{}, err
	}

	var attempts []attemptRecord
	attemptPath := filepath.Join(resultsDir, "attempts.jsonl")
	if _, err := os.Stat(attemptPath); err == nil {
		_ = readJSONLines(attemptPath, func(line []byte) error {
			var rec attemptRecord
			if json.Unmarshal(line, &rec) == nil {
				attempts = append(attempts, rec)
			}
			return nil
		})
	}

	sum := serveSummary{
		Cycles:            len(data.Cycles),
		ModelCalls:        data.TotalCalls,
		TotalPromptTokens: data.TotalPromptTokens,
		TotalCompTokens:   data.TotalCompTokens,
		TotalCostUSD:      data.TotalCostUSD,
	}
	for _, a := range attempts {
		switch {
		case a.Kind == "tool":
			sum.ToolCalls++
		case a.Kind == "heal" && a.Accepted:
			sum.AcceptedPatches++
		case a.Kind == "attack" && a.Accepted:
			sum.AdmittedSchedules++
		}
	}
	if len(data.Cycles) > 0 {
		last := data.Cycles[len(data.Cycles)-1]
		sum.LatestSuite = fmt.Sprintf("%d/%d", last.PassedAfter, last.Total)
		sum.LatestBranch = last.Branch
	}

	// Newest first (TS is RFC3339 UTC, lexicographically ordered).
	feed := append([]attemptRecord(nil), attempts...)
	sort.SliceStable(feed, func(i, j int) bool { return feed[i].TS > feed[j].TS })
	if len(feed) > 80 {
		feed = feed[:80]
	}

	return serveState{
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		Summary:   sum,
		Cycles:    data.Cycles,
		Routing:   data.Routing,
		Attempts:  feed,
	}, nil
}
