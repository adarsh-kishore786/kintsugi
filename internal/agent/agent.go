package agent

import (
	"context"

	"github.com/adarsh-kishore786/kintsugi/internal/model"
)

// Patch is one candidate repair.
type Patch struct {
	Diff  string
	Model string
}

// Fixer turns a failing trace into candidate patches. The real implementation
// calls Nexus once per attempt and returns a unified diff against store/.
type Fixer interface {
	Propose(ctx context.Context, failure model.Verdict, trace []model.Entry) ([]Patch, error)
}

// StubFixer is a placeholder until the orchestrator lands.
type StubFixer struct{}

func (StubFixer) Propose(context.Context, model.Verdict, []model.Entry) ([]Patch, error) {
	return nil, nil
}
