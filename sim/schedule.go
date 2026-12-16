package sim

import (
	"encoding/json"
	"fmt"
	"os"
)

// Schedule is the input script for one simulation run.
type Schedule struct {
	Seed   int64   `json:"seed"`
	Nodes  int     `json:"nodes"`
	Events []Event `json:"events"`
}

// Event is either a client operation or a fault injection.
type Event struct {
	At    int64  `json:"at"`
	Op    *Op    `json:"op,omitempty"`
	Fault *Fault `json:"fault,omitempty"`
}

// Op is one client operation in a schedule.
type Op struct {
	ID     int    `json:"id"`
	Client int    `json:"client"`
	Kind   string `json:"kind"` // put, get, delete
	Key    string `json:"key"`
	Value  string `json:"value,omitempty"`
	To     int    `json:"to"`
}

// Fault is one timed fault event in a schedule.
type Fault struct {
	Kind  string `json:"kind"` // crash, restart, partition, heal, delay, drop, duplicate, reorder
	Node  int    `json:"node,omitempty"`
	A     int    `json:"a,omitempty"`
	B     int    `json:"b,omitempty"`
	Ticks int64  `json:"ticks,omitempty"`
}

// ParseSchedule decodes a schedule JSON document.
func ParseSchedule(data []byte) (Schedule, error) {
	var s Schedule
	if err := json.Unmarshal(data, &s); err != nil {
		return Schedule{}, fmt.Errorf("parse schedule: %w", err)
	}
	return s, nil
}

// LoadSchedule reads and decodes a schedule JSON file.
func LoadSchedule(path string) (Schedule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Schedule{}, err
	}
	return ParseSchedule(data)
}
