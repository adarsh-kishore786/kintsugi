package runner

import (
	"github.com/adarsh-kishore786/kintsugi/internal/model"
	"github.com/adarsh-kishore786/kintsugi/internal/sim"
)

type Result struct {
	Schedule model.Schedule
	Verdict  model.Verdict
	Trace    []model.Entry
}

type Summary struct {
	Total    int
	Passed   int
	Failed   int
	Failures []Result
}

// RunAll executes every schedule and keeps the failing traces for the repair
// loop. Passing traces are dropped to keep memory bounded.
func RunAll(schedules []model.Schedule) Summary {
	var s Summary
	for _, schedule := range schedules {
		res := sim.Run(schedule)
		s.Total++
		if res.Verdict.Pass {
			s.Passed++
			continue
		}
		s.Failed++
		s.Failures = append(s.Failures, Result{
			Schedule: res.Schedule,
			Verdict:  res.Verdict,
			Trace:    res.Trace,
		})
	}
	return s
}
