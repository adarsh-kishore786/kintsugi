package orchestrate

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

func writeSuiteSchedule(t *testing.T, root string, s sim.Schedule) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "suites", "train"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "suites", "train", "schedule.json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestComputeStatsUsesSuiteAndRuns(t *testing.T) {
	root := newRoot(t)
	writeSuiteSchedule(t, root, validSchedule())

	res, err := ComputeStats(root)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Total != 1 || res.Stats.Passed != 0 || res.Stats.Failed != 1 {
		t.Fatalf("stats = %+v", res.Stats)
	}
	if len(res.Results) != 1 || res.Results[0].Pass {
		t.Fatalf("results = %+v", res.Results)
	}
	if res.Stats.Updated == "" {
		t.Fatal("updated telemetry missing")
	}
}

func TestComputeStatsMissingSuiteIsEmpty(t *testing.T) {
	root := t.TempDir()
	res, err := ComputeStats(root)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Total != 0 || res.Stats.Passed != 0 || res.Stats.Failed != 0 || len(res.Results) != 0 {
		t.Fatalf("stats = %+v, want empty", res.Stats)
	}
}

func TestServeHTTPRoutesAreReadOnly(t *testing.T) {
	root := newRoot(t)
	writeSuiteSchedule(t, root, validSchedule())
	server := httptest.NewServer(newServeHandler(root))
	defer server.Close()

	resp, err := server.Client().Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "read-only") {
		t.Fatalf("GET / = %d %q", resp.StatusCode, body)
	}

	resp, err = server.Client().Get(server.URL + "/api/stats")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/stats = %d: %s", resp.StatusCode, body)
	}
	var stats Stats
	if err := json.Unmarshal(body, &stats); err != nil {
		t.Fatalf("stats JSON = %s: %v", body, err)
	}
	if stats.Total != 1 || stats.Failed != 1 || stats.Updated == "" {
		t.Fatalf("stats = %+v", stats)
	}

	resp, err = server.Client().Get(server.URL + "/api/results")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/results = %d: %s", resp.StatusCode, body)
	}
	var results ServeResult
	if err := json.Unmarshal(body, &results); err != nil {
		t.Fatalf("results JSON = %s: %v", body, err)
	}
	if len(results.Results) != 1 || results.Results[0].Pass {
		t.Fatalf("results = %+v", results)
	}

	// The server must not write anything, including through its routes.
	before := dirFingerprint(t, root)
	resp, err = server.Client().Get(server.URL + "/api/stats")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if after := dirFingerprint(t, root); before != after {
		t.Fatal("serve route mutated the filesystem")
	}
}

func TestServeEventsSendsInitialCounters(t *testing.T) {
	root := newRoot(t)
	writeSuiteSchedule(t, root, validSchedule())
	server := httptest.NewServer(newServeHandler(root))
	defer server.Close()

	resp, err := server.Client().Get(server.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/events = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); !strings.Contains(got, "text/event-stream") {
		t.Fatalf("Content-Type = %q", got)
	}
	sc := bufio.NewScanner(resp.Body)
	var data string
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data:") {
			data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			break
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	var stats Stats
	if err := json.Unmarshal([]byte(data), &stats); err != nil {
		t.Fatalf("SSE data = %q: %v", data, err)
	}
	if stats.Total != 1 || stats.Failed != 1 {
		t.Fatalf("SSE stats = %+v", stats)
	}
}

func TestServeOnListener(t *testing.T) {
	root := newRoot(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- serveOnListener(ln, root, pw, true) }()
	line, err := bufio.NewReader(pr).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(line, "\"url\":\"http://127.0.0.1:") {
		t.Fatalf("startup line = %q", line)
	}
	_ = ln.Close()
	<-done
	_ = pw.Close()
}

// dirFingerprint hashes the tree under root so read-only behavior can be
// asserted without depending on mtimes.
func dirFingerprint(t *testing.T, root string) string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, rel := range paths {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(h, "%s\x00%d\x00", rel, len(raw))
		h.Write(raw)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
