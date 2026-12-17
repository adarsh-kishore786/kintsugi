package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

type runnerOutput struct {
	Trace     string `json:"trace"`
	Truncated bool   `json:"truncated"`
}

func main() {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fatal(err)
	}
	schedule, err := sim.ParseSchedule(raw)
	if err != nil {
		fatal(err)
	}

	s := sim.New(schedule)
	trace := s.Run()
	data, err := trace.JSONL()
	if err != nil {
		fatal(err)
	}

	if err := json.NewEncoder(os.Stdout).Encode(runnerOutput{
		Trace:     string(data),
		Truncated: s.Truncated,
	}); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
