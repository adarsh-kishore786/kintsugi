package dashboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

type Stats struct {
	Total   int    `json:"total"`
	Passed  int    `json:"passed"`
	Failed  int    `json:"failed"`
	Updated string `json:"updated"`
}

// Serve exposes a read-only stats API and an SSE stream, plus the built
// dashboard if it exists.
func Serve(addr string, stats func() Stats) error {
	http.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(stats())
	})

	http.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				data, _ := json.Marshal(stats())
				fmt.Fprintf(w, "data: %s\n\n", data)
				flusher.Flush()
			}
		}
	})

	root := "web"
	if _, err := os.Stat("web/dist"); err == nil {
		root = "web/dist"
	}
	http.Handle("/", http.FileServer(http.Dir(root)))

	return http.ListenAndServe(addr, nil)
}
