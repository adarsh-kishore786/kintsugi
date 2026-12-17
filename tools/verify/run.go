package verify

import (
	"bytes"
	"fmt"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

// RunResult is the result of running one schedule against the compiled-in
// store and checking the resulting trace.
type RunResult struct {
	Trace     Trace
	Verdict   Verdict
	Truncated bool
}

// Run executes schedule against the compiled-in store and checks the trace.
func Run(schedule sim.Schedule) (RunResult, error) {
	data, truncated, err := runRaw(schedule)
	if err != nil {
		return RunResult{}, err
	}
	trace, err := ParseTrace(bytes.NewReader(data))
	if err != nil {
		return RunResult{}, err
	}
	return RunResult{
		Trace:     trace,
		Verdict:   Check(schedule, trace),
		Truncated: truncated,
	}, nil
}

func runRaw(schedule sim.Schedule) ([]byte, bool, error) {
	s := sim.New(schedule)
	rawTrace := s.Run()
	data, err := rawTrace.JSONL()
	if err != nil {
		return nil, false, fmt.Errorf("encode trace: %w", err)
	}
	return data, s.Truncated, nil
}
