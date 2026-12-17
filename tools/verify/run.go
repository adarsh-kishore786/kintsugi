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
	s := sim.New(schedule)
	rawTrace := s.Run()
	trace, err := traceFromSim(rawTrace)
	if err != nil {
		return RunResult{}, err
	}
	return RunResult{
		Trace:     trace,
		Verdict:   Check(schedule, trace),
		Truncated: s.Truncated,
	}, nil
}

func traceFromSim(raw sim.Trace) (Trace, error) {
	data, err := raw.JSONL()
	if err != nil {
		return nil, fmt.Errorf("encode trace: %w", err)
	}
	return ParseTrace(bytes.NewReader(data))
}
