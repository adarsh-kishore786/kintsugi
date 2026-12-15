package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/adarsh-kishore786/kintsugi/internal/dashboard"
	"github.com/adarsh-kishore786/kintsugi/internal/runner"
	"github.com/adarsh-kishore786/kintsugi/internal/sim"
	"github.com/adarsh-kishore786/kintsugi/internal/suite"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "sim":
		runSim(os.Args[2:])
	case "replay":
		runReplay(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `kintsugi — deterministic fault simulation and repair

  kintsugi sim    -suite suites/train
  kintsugi replay -schedule suites/train/seed-001.json
  kintsugi serve  -addr :8080 -suite suites/train`)
}

func runSim(args []string) {
	fs := flag.NewFlagSet("sim", flag.ExitOnError)
	dir := fs.String("suite", "suites/train", "suite directory")
	fs.Parse(args)

	schedules, err := suite.LoadDir(*dir)
	if err != nil {
		fatal(err)
	}

	summary := runner.RunAll(schedules)
	fmt.Printf("schedules=%d passed=%d failed=%d\n", summary.Total, summary.Passed, summary.Failed)
	for _, f := range summary.Failures {
		fmt.Printf("FAIL seed=%d invariant=%s detail=%s\n", f.Schedule.Seed, f.Verdict.Invariant, f.Verdict.Detail)
	}
}

func runReplay(args []string) {
	fs := flag.NewFlagSet("replay", flag.ExitOnError)
	path := fs.String("schedule", "", "schedule JSON file")
	fs.Parse(args)
	if *path == "" {
		fatal(fmt.Errorf("-schedule is required"))
	}

	schedule, err := suite.LoadFile(*path)
	if err != nil {
		fatal(err)
	}

	res := sim.Run(schedule)
	enc := json.NewEncoder(os.Stdout)
	for _, entry := range res.Trace {
		if err := enc.Encode(entry); err != nil {
			fatal(err)
		}
	}
	fmt.Fprintf(os.Stderr, "pass=%v invariant=%s\n", res.Verdict.Pass, res.Verdict.Invariant)
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", ":8080", "listen address")
	dir := fs.String("suite", "suites/train", "suite directory")
	fs.Parse(args)

	schedules, err := suite.LoadDir(*dir)
	if err != nil {
		fatal(err)
	}
	summary := runner.RunAll(schedules)

	stats := func() dashboard.Stats {
		return dashboard.Stats{
			Total:   summary.Total,
			Passed:  summary.Passed,
			Failed:  summary.Failed,
			Updated: time.Now().Format(time.RFC3339),
		}
	}

	fmt.Printf("dashboard on http://localhost%s\n", *addr)
	fatal(dashboard.Serve(*addr, stats))
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
