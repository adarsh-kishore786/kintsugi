// Command vizserver serves the demo/ visualization pages and a small
// read-only live-data endpoint derived from agents/results.
//
// Run one visualization with e.g.:
//
//	go run ./demo/vizserver -addr :8103 -open /kintsugi/
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func main() {
	addr := flag.String("addr", ":8091", "HTTP listen address")
	root := flag.String("root", ".", "repo root")
	openPath := flag.String("open", "", "URL path to open in the browser")
	flag.Parse()

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vizserver:", err)
		os.Exit(1)
	}
	demoDir := filepath.Join(absRoot, "demo")

	mux := http.NewServeMux()
	mux.HandleFunc("/api/live", func(w http.ResponseWriter, r *http.Request) {
		setNoCache(w)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(liveData(absRoot))
	})
	mux.Handle("/", noCache(http.FileServer(http.Dir(demoDir))))

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vizserver: cannot listen on %s: %v\n", *addr, err)
		os.Exit(1)
	}

	url := "http://127.0.0.1" + *addr
	if strings.HasPrefix(*addr, ":") {
		url = "http://127.0.0.1" + *addr
	} else if !strings.HasPrefix(*addr, "http") {
		url = "http://" + *addr
	}
	if *openPath != "" {
		url += *openPath
	}
	fmt.Printf("kintsugi visualization: %s\n", url)
	fmt.Printf("serving: %s (cache disabled)\n", demoDir)
	if *openPath != "" {
		openBrowser(url)
	}
	if err := http.Serve(ln, mux); err != nil {
		fmt.Fprintln(os.Stderr, "vizserver:", err)
		os.Exit(1)
	}
}

func setNoCache(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setNoCache(w)
		h.ServeHTTP(w, r)
	})
}

type livePayload struct {
	Report map[string]any `json:"report,omitempty"`
	Cycles []map[string]any `json:"cycles,omitempty"`
	Suite  []string       `json:"suite,omitempty"`
}

func liveData(root string) livePayload {
	var p livePayload
	reportPath := filepath.Join(root, "agents", "results", "report.json")
	if raw, err := os.ReadFile(reportPath); err == nil {
		_ = json.Unmarshal(raw, &p.Report)
	}
	cyclePath := filepath.Join(root, "agents", "results", "cycles.jsonl")
	if f, err := os.Open(cyclePath); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var c map[string]any
			if json.Unmarshal(sc.Bytes(), &c) == nil {
				p.Cycles = append(p.Cycles, c)
			}
		}
	}
	suiteDir := filepath.Join(root, "suites", "train")
	if entries, err := os.ReadDir(suiteDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
				p.Suite = append(p.Suite, e.Name())
			}
		}
		sort.Strings(p.Suite)
	}
	return p
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	default:
		if _, err := exec.LookPath("xdg-open"); err == nil {
			cmd = exec.Command("xdg-open", url)
		} else if _, err := exec.LookPath("python3"); err == nil {
			cmd = exec.Command("python3", "-m", "webbrowser", url)
		}
	}
	if cmd != nil {
		_ = cmd.Start()
	}
}
