package suite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/internal/model"
)

// LoadDir reads every .json schedule in a directory, sorted by filename so the
// run order is stable.
func LoadDir(dir string) ([]model.Schedule, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	var schedules []model.Schedule
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		var s model.Schedule
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, err
		}
		schedules = append(schedules, s)
	}
	return schedules, nil
}

// LoadFile reads one schedule.
func LoadFile(path string) (model.Schedule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Schedule{}, err
	}
	var s model.Schedule
	err = json.Unmarshal(data, &s)
	return s, err
}
