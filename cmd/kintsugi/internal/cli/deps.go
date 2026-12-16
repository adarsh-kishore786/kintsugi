package cli

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/cmd/kintsugi/commands/bounds"
)

// Options are the parsed flags for each subcommand. They are passed to the
// dependency function fields below once the real backends exist.
type GenerateOptions struct {
	Seed      int64
	Count     int
	Profile   string
	Out       string
	SeedSuite bool
}

type RunOptions struct {
	Schedule        string
	Store           string
	FailOnViolation bool
}

type CheckOptions struct {
	Trace string
}

type ReplayOptions struct {
	Schedule string
	Times    int
	Against  string
}

type ValidateOptions struct {
	Proposal   string
	Generation int
}

type AdmitOptions struct {
	Proposals  string
	Generation int
}

type FeedbackOptions struct {
	Generation int
	Schedule   string
}

type PatchOptions struct {
	Diff  string
	Suite string
}

type LoopOptions struct {
	HealConcurrency int
	Budget          string
	Admission       string
	AttackRate      float64
}

type ServeOptions struct {
	Port int
}

// Deps holds injectable function fields for every subcommand backend.
// Nil fields mean the backend is not wired yet and the command exits 2
// with "not implemented".
type Deps struct {
	Generate func(context.Context, GenerateOptions) (any, error)
	Run      func(context.Context, RunOptions) (any, error)
	Check    func(context.Context, CheckOptions) (any, error)
	Replay   func(context.Context, ReplayOptions) (any, error)
	Validate func(context.Context, ValidateOptions) (any, error)
	Admit    func(context.Context, AdmitOptions) (any, error)
	Bounds   func(context.Context) (bounds.Bounds, error)
	Feedback func(context.Context, FeedbackOptions) (any, error)
	Patch    func(context.Context, PatchOptions) (any, error)
	Loop     func(context.Context, LoopOptions) (any, error)
	Serve    func(context.Context, ServeOptions) error
	Version  func(context.Context) (any, error)
}

// DefaultDeps returns the dependency set backed by the real in-repo
// packages. Remaining nil fields are wired in as their packages land.
func DefaultDeps() Deps {
	return Deps{
		Bounds: func(context.Context) (bounds.Bounds, error) {
			b := bounds.Current()
			if err := b.Validate(); err != nil {
				return bounds.Bounds{}, err
			}
			return b, nil
		},
	}
}
