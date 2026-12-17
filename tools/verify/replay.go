package verify

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

// ReplayResult reports the outcome of a deterministic replay check.
type ReplayResult struct {
	OK         bool   `json:"ok"`
	Runs       int    `json:"runs"`
	FailedRun  int    `json:"failed_run"`  // 1-based run index; 0 if the stored trace differed
	FailedLine int    `json:"failed_line"` // 1-based line number; 0 if not line-specific
	Detail     string `json:"detail"`
}

// Replay runs schedule times times with fresh simulator/store instances
// and requires every run to produce byte-identical trace JSONL. If against
// is non-nil, the first run must also match that stored trace.
func Replay(schedule sim.Schedule, times int, against []byte) (ReplayResult, error) {
	if times <= 0 {
		return ReplayResult{}, fmt.Errorf("replay times must be > 0, got %d", times)
	}

	first, _, err := runRaw(schedule)
	if err != nil {
		return ReplayResult{}, err
	}
	for i := 2; i <= times; i++ {
		next, _, err := runRaw(schedule)
		if err != nil {
			return ReplayResult{}, fmt.Errorf("run %d: %w", i, err)
		}
		if !bytes.Equal(first, next) {
			line := firstMismatchLine(first, next)
			return ReplayResult{
				OK:         false,
				Runs:       i,
				FailedRun:  i,
				FailedLine: line,
				Detail:     fmt.Sprintf("run %d differs from run 1 at line %d", i, line),
			}, nil
		}
	}

	if against != nil && !bytes.Equal(first, against) {
		line := firstMismatchLine(first, against)
		return ReplayResult{
			OK:         false,
			Runs:       times,
			FailedRun:  0,
			FailedLine: line,
			Detail:     fmt.Sprintf("stored trace differs from run 1 at line %d", line),
		}, nil
	}

	return ReplayResult{OK: true, Runs: times}, nil
}

func firstMismatchLine(a, b []byte) int {
	al := strings.Split(string(a), "\n")
	bl := strings.Split(string(b), "\n")
	for i := 0; i < len(al) || i < len(bl); i++ {
		if i >= len(al) || i >= len(bl) || al[i] != bl[i] {
			return i + 1
		}
	}
	return 0
}
