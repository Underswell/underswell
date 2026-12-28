package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"underswell/internal/sandbox"
	"underswell/internal/sourcedriver"
)

// The engine's TargetReader and Lander ports over the sandbox engine's single-use containers. Only
// a completed answer is a fact: every other outcome is an error, on which Engine.Land settles
// nothing.

type targetReadRunner interface {
	ReadTarget(ctx context.Context, req sandbox.TargetReadRequest) (sandbox.TargetReadResult, error)
}

type landRunner interface {
	Land(ctx context.Context, req sandbox.LandRequest) (sandbox.Landed, error)
}

var (
	_ targetReadRunner = (*sandbox.Engine)(nil)
	_ landRunner       = (*sandbox.Engine)(nil)
	_ TargetReader     = SandboxTargets{}
	_ Lander           = SandboxLander{}
)

// SandboxTargets reads the target ref through the target-read container.
type SandboxTargets struct {
	Reads    targetReadRunner
	Instance string // the engine's --instance
}

// ReadTarget returns the target's commit. The reader's codes target-unreadable and symbolic-target
// (a ref that is missing, symbolic or names no commit) wrap ErrTargetNotACommit; any other code or
// failure is an unknown target. The code metadata is a MetadataError with the refused path.
func (s SandboxTargets) ReadTarget(ctx context.Context, volume, ref, base string) (string, error) {
	res, err := s.Reads.ReadTarget(ctx, sandbox.TargetReadRequest{Instance: s.Instance, ProjectVolume: volume, TargetRef: ref, Base: base})
	switch {
	case err != nil:
		return "", fmt.Errorf("target read: %w", err)
	case res.Code == sourcedriver.CodeTargetUnreadable || res.Code == sourcedriver.CodeSymbolicTarget:
		return "", fmt.Errorf("target read: %s: %w", res.Code, ErrTargetNotACommit)
	case res.Code == sourcedriver.CodeMetadata:
		return "", fmt.Errorf("target read: %w", &MetadataError{Path: res.Path})
	case res.Code != "":
		return "", fmt.Errorf("target read: %s", res.Code)
	}
	return res.Commit, nil
}

// SandboxLander runs the project-writer container.
type SandboxLander struct {
	Runs     landRunner
	Instance string // the engine's --instance
}

// Land returns an update, or a known refusal with its code as the reason and the commit the writer
// observed, if it read one. A retryable or unknown code and any failure are errors.
func (s SandboxLander) Land(ctx context.Context, req LandRequest) (LandWrite, error) {
	res, err := s.Runs.Land(ctx, sandbox.LandRequest{Instance: s.Instance, DecisionID: req.DecisionID, ProjectVolume: req.ProjectVolume, Attempt: req.Attempt,
		TargetRef: req.TargetRef, Old: req.Old, New: req.New})
	switch {
	case err != nil:
		return LandWrite{}, fmt.Errorf("land: %w", err)
	case res.Code == sourcedriver.LandUpdated:
		return LandWrite{Updated: true}, nil
	case slices.Contains(sourcedriver.LandRefusals, res.Code):
		return LandWrite{Refused: res.Code, Observed: res.Observed}, nil
	}
	return LandWrite{}, errors.New("land: the writer's outcome is not known: " + res.Code)
}
