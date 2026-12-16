// Package sim implements the deterministic simulator's environment.
//
// The simulator owns every physical fact: virtual time, network links,
// latency, faults, delivery, drops, and delays. The store under test owns
// every protocol decision. The schedule is the input; the trace is the
// output.
package sim

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/adarsh-kishore786/kintsugi/store"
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
	Kind string `json:"kind"` // crash, restart, partition, heal
	Node int    `json:"node,omitempty"`
	A    int    `json:"a,omitempty"`
	B    int    `json:"b,omitempty"`
}

// Sim holds the deterministic testing environment for one run.
type Sim struct {
	Schedule Schedule
	Cluster  *store.Cluster
}

// New creates a simulation environment and its n-node cluster from a
// schedule.
func New(schedule Schedule) *Sim {
	n := schedule.Nodes
	if n < 1 {
		n = 1
	}

	return &Sim{
		Schedule: schedule,
		Cluster:  store.New(n),
	}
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

// Load creates a simulation environment from a schedule file.
func Load(path string) (*Sim, error) {
	schedule, err := LoadSchedule(path)
	if err != nil {
		return nil, err
	}
	return New(schedule), nil
}

// Delay returns how many virtual ticks a message takes to propagate from
// one node to another.
//
// TODO(physics): replace the constant with per-link base latency, jitter,
// and active delay faults once the schedule can modify network physics.
func (s *Sim) Delay(from, to int) int64 {
	return 1
}
