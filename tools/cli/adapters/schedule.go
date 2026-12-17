package adapters

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/sim"
)

// scheduleSearchDirs are the suite locations searched when --schedule is
// given a schedule id rather than a file path. The spec locations come
// first; agents/suite/train is kept as a compatibility fallback for the
// harness placeholder suite.
var scheduleSearchDirs = []string{
	"suites/train",
	"suites/heldout",
	filepath.Join("agents", "suite", "train"),
}

// loadScheduleArg resolves a schedule file path or schedule id and loads
// it. A schedule id is matched against <id>.json (or <id> when it already
// carries a .json suffix) in the suite directories, in deterministic order.
func loadScheduleArg(arg string) (sim.Schedule, error) {
	info, err := os.Stat(arg)
	if err == nil {
		if info.IsDir() {
			return sim.Schedule{}, fmt.Errorf("%s: is a directory, want a schedule file", arg)
		}
		return sim.LoadSchedule(arg)
	}
	if !os.IsNotExist(err) {
		return sim.Schedule{}, err
	}

	if !strings.ContainsAny(arg, `/\`) {
		names := []string{arg}
		if !strings.HasSuffix(arg, ".json") {
			names = append(names, arg+".json")
		}
		for _, dir := range scheduleSearchDirs {
			for _, name := range names {
				candidate := filepath.Join(dir, name)
				candInfo, statErr := os.Stat(candidate)
				if statErr != nil || candInfo.IsDir() {
					continue
				}
				return sim.LoadSchedule(candidate)
			}
		}
	}
	return sim.Schedule{}, err
}
