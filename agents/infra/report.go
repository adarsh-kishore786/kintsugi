package infra

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type routingRow struct {
	Model        string  `json:"model"`
	Calls        int     `json:"calls"`
	HealCalls    int     `json:"healCalls"`
	AttackCalls  int     `json:"attackCalls"`
	HealAccepted int     `json:"healAccepted"`
	Violations   int     `json:"attackViolations"`
	AvgLatencyMs int64   `json:"avgLatencyMs"`
	PromptTokens int     `json:"promptTokens"`
	CompTokens   int     `json:"completionTokens"`
	CostUSD      float64 `json:"costUsd"`
}

type reportData struct {
	GeneratedAt       string        `json:"generatedAt"`
	Cycles            []cycleRecord `json:"cycles"`
	Routing           []routingRow  `json:"routing"`
	TotalCalls        int           `json:"totalCalls"`
	TotalCostUSD      float64       `json:"totalCostUsd"`
	TotalPromptTokens int           `json:"totalPromptTokens"`
	TotalCompTokens   int           `json:"totalCompletionTokens"`
}

// loadReportData aggregates cycles.jsonl and attempts.jsonl into the
// report data (growth curve + routing table). Missing files are fine.
func loadReportData(resultsDir string) (reportData, error) {
	data := reportData{GeneratedAt: time.Now().UTC().Format(time.RFC3339)}

	cyclePath := filepath.Join(resultsDir, "cycles.jsonl")
	if _, err := os.Stat(cyclePath); err == nil {
		if err := readJSONLines(cyclePath, func(line []byte) error {
			var c cycleRecord
			if err := json.Unmarshal(line, &c); err != nil {
				return err
			}
			data.Cycles = append(data.Cycles, c)
			return nil
		}); err != nil {
			return reportData{}, err
		}
	}

	rows := map[string]*routingRow{}
	latencySums := map[string]int64{}
	attemptPath := filepath.Join(resultsDir, "attempts.jsonl")
	if _, err := os.Stat(attemptPath); err == nil {
		if err := readJSONLines(attemptPath, func(line []byte) error {
			var rec attemptRecord
			if err := json.Unmarshal(line, &rec); err != nil {
				return err
			}
			if rec.Kind != "heal" && rec.Kind != "attack" {
				return nil
			}
			model := rec.ModelServed
			if model == "" {
				model = "(call failed)"
			}
			row := rows[model]
			if row == nil {
				row = &routingRow{Model: model}
				rows[model] = row
			}
			row.Calls++
			data.TotalCalls++
			switch rec.Kind {
			case "heal":
				row.HealCalls++
				if rec.Accepted {
					row.HealAccepted++
				}
			case "attack":
				row.AttackCalls++
				if rec.Violation {
					row.Violations++
				}
			}
			row.PromptTokens += rec.PromptTokens
			row.CompTokens += rec.CompTokens
			row.CostUSD += rec.CostUSD
			latencySums[model] += rec.LatencyMs
			data.TotalPromptTokens += rec.PromptTokens
			data.TotalCompTokens += rec.CompTokens
			data.TotalCostUSD += rec.CostUSD
			return nil
		}); err != nil {
			return reportData{}, err
		}
	}

	models := make([]string, 0, len(rows))
	for m := range rows {
		models = append(models, m)
	}
	sort.Strings(models)
	for _, m := range models {
		row := rows[m]
		if row.Calls > 0 {
			row.AvgLatencyMs = latencySums[m] / int64(row.Calls)
		}
		data.Routing = append(data.Routing, *row)
	}
	return data, nil
}

func readJSONLines(path string, fn func([]byte) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if err := fn([]byte(line)); err != nil {
			return err
		}
	}
	return sc.Err()
}

func runReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	resultsDir := fs.String("results", "agents/results", "results dir containing attempts.jsonl and cycles.jsonl")
	out := fs.String("out", "", "output HTML path (default <results>/report.html)")
	_ = fs.Parse(args)
	if *out == "" {
		*out = filepath.Join(*resultsDir, "report.html")
	}

	data, err := loadReportData(*resultsDir)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(*resultsDir, 0o755); err != nil {
		return err
	}
	// Write JSON.
	jsonPath := filepath.Join(*resultsDir, "report.json")
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(jsonPath, append(raw, '\n'), 0o644); err != nil {
		return err
	}

	// Write HTML.
	if err := os.WriteFile(*out, []byte(renderReportHTML(data)), 0o644); err != nil {
		return err
	}

	// Print summary.
	fmt.Printf("== Kintsugi report ==\ncycles: %d  model calls: %d  cost: $%.5f\n", len(data.Cycles), data.TotalCalls, data.TotalCostUSD)
	if len(data.Routing) == 0 {
		fmt.Println("routing table: (no model calls logged yet)")
	} else {
		fmt.Printf("%-42s %5s %5s %5s %8s %10s %10s\n", "served model", "calls", "heal", "atk", "accept", "avg ms", "cost $")
		for _, r := range data.Routing {
			fmt.Printf("%-42s %5d %5d %5d %8d %10d %10.5f\n", r.Model, r.Calls, r.HealCalls, r.AttackCalls, r.HealAccepted, r.AvgLatencyMs, r.CostUSD)
		}
	}
	fmt.Printf("report: %s\njson:   %s\n", *out, jsonPath)
	return nil
}

func renderReportHTML(d reportData) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>Kintsugi report</title><style>
body{background:#0e1116;color:#dce3ec;font:14px/1.5 ui-sans-serif,system-ui,sans-serif;padding:28px 36px}
h1{font-size:22px;color:#d4a544}h2{font-size:14px;color:#d4a544;text-transform:uppercase;letter-spacing:1.4px;margin:26px 0 10px;border-bottom:1px solid #2a3340;padding-bottom:6px}
table{border-collapse:collapse;width:100%;font-size:13px}th,td{text-align:left;padding:6px 9px;border-bottom:1px solid #2a3340}th{color:#8b98a8;font-size:11px;text-transform:uppercase}
code{font-family:ui-monospace,monospace;color:#d4a544}.ok{color:#4cc38a}.bad{color:#e5484d}.muted{color:#8b98a8}
</style></head><body>`)
	fmt.Fprintf(&b, `<h1>Kintsugi — harness report</h1><p class="muted">generated %s</p>`, html.EscapeString(d.GeneratedAt))

	b.WriteString(`<h2>Summary</h2><table><tr><th>cycles</th><th>model calls</th><th>prompt tokens</th><th>completion tokens</th><th>cost (USD)</th></tr>`)
	fmt.Fprintf(&b, `<tr><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>$%.5f</td></tr></table>`,
		len(d.Cycles), d.TotalCalls, d.TotalPromptTokens, d.TotalCompTokens, d.TotalCostUSD)

	b.WriteString(`<h2>Nexus routing table (served model per call)</h2><table><tr><th>served model</th><th>calls</th><th>heal</th><th>attack</th><th>heal accepted</th><th>attack violations</th><th>avg latency ms</th><th>prompt tok</th><th>completion tok</th><th>cost $</th></tr>`)
	for _, r := range d.Routing {
		fmt.Fprintf(&b, `<tr><td><code>%s</code></td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%.5f</td></tr>`,
			html.EscapeString(r.Model), r.Calls, r.HealCalls, r.AttackCalls, r.HealAccepted, r.Violations, r.AvgLatencyMs, r.PromptTokens, r.CompTokens, r.CostUSD)
	}
	if len(d.Routing) == 0 {
		b.WriteString(`<tr><td colspan="10" class="muted">no model calls logged yet</td></tr>`)
	}
	b.WriteString(`</table>`)

	b.WriteString(`<h2>Growth curve (cycles)</h2><table><tr><th>cycle</th><th>branch</th><th>base</th><th>passed before</th><th>failures</th><th>attack admitted</th><th>heal accepted</th><th>kind</th><th>passed after</th><th>heldout</th><th>Δ gap</th><th>msgs/write</th><th>p95 ticks</th><th>read p95</th><th>writes/tick@SLA</th><th>durable-amp</th><th>patches</th><th>tools</th><th>commit</th></tr>`)
	for _, c := range d.Cycles {
		heal := `<span class="bad">no</span>`
		if c.HealAccepted {
			heal = `<span class="ok">yes</span>`
		}
		kind := "heal"
		if c.Refactor {
			kind = "refactor"
		}
		held := "—"
		delta := "—"
		if c.HeldoutTotal > 0 {
			held = fmt.Sprintf("%d/%d", c.HeldoutPassed, c.HeldoutTotal)
			tr := 100 * float64(c.PassedAfter) / float64(c.Total)
			he := 100 * float64(c.HeldoutPassed) / float64(c.HeldoutTotal)
			delta = fmt.Sprintf("%+.0fpp", tr-he)
		}
		eff := "—"
		if c.MsgsPerWrite > 0 {
			eff = fmt.Sprintf("%.1f", c.MsgsPerWrite)
		}
		p95 := "—"
		if c.TicksToCommit > 0 {
			p95 = fmt.Sprintf("%d", c.TicksToCommit)
		}
		readP95 := "—"
		if c.TicksToReadP95 > 0 {
			readP95 = fmt.Sprintf("%d", c.TicksToReadP95)
		}
		tp := "—"
		if c.ThroughputAtSla > 0 {
			tp = fmt.Sprintf("%.4f", c.ThroughputAtSla)
		}
		damp := "—"
		if c.DurableAmp > 0 {
			damp = fmt.Sprintf("%.1f", c.DurableAmp)
		}
		fmt.Fprintf(&b, `<tr><td>%d</td><td><code>%s</code></td><td><code>%s</code></td><td>%d/%d</td><td>%d</td><td>%d</td><td>%s</td><td>%s</td><td>%d/%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%d</td><td>%d</td><td><code>%s</code></td></tr>`,
			c.Cycle, html.EscapeString(c.Branch), html.EscapeString(c.Base), c.PassedBefore, c.Total, c.Failures, c.AttackAdmitted, heal, kind, c.PassedAfter, c.Total, held, delta, eff, p95, readP95, tp, damp, c.PatchAttempts, c.ToolCalls, html.EscapeString(c.Commit))
	}
	if len(d.Cycles) == 0 {
		b.WriteString(`<tr><td colspan="19" class="muted">no cycles logged yet</td></tr>`)
	}
	b.WriteString(`</table></body></html>`)
	return b.String()
}
