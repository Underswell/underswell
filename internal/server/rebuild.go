package server

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/api"
	"underswell/internal/engine"
)

// rebuilds is the engine's rebuild, a port separate from runs.
type rebuilds interface {
	Rebuild(ctx, run context.Context, r engine.RebuildRequest) (engine.Submitted, error)
}

var (
	_ rebuilds     = (*engine.Engine)(nil)
	_ api.Rebuilds = (*starter)(nil)
)

// Rebuild asks the engine to rebuild a stale candidate as the account that asks, runs it in the process's context
// and logs how it ended; the engine's refusals are named by the API's errors, its own error kept wrapped.
func (s *starter) Rebuild(ctx context.Context, t api.RebuildTask) (api.Created, error) {
	rb, ok := s.engine.(rebuilds)
	if !ok {
		return api.Created{}, fmt.Errorf("server: %w", api.ErrRebuildNotConfigured)
	}
	sub, err := rb.Rebuild(ctx, s.run, engine.RebuildRequest{SourceTaskID: t.TaskID, CreatedBy: t.RequestedBy, Try: t.Try})
	for _, m := range []struct{ engine, api error }{{engine.ErrLandBusy, api.ErrLandBusy}, {engine.ErrRebuildNotConfigured, api.ErrRebuildNotConfigured},
		{engine.ErrMultiStepMoved, api.ErrMultiStepMoved}, {engine.ErrNotRebuildable, api.ErrNotRebuildable}, {engine.ErrNotStale, api.ErrNotStale}} {
		if errors.Is(err, m.engine) {
			return api.Created{}, fmt.Errorf("server: %w: %w", m.api, err)
		}
	}
	if err != nil {
		return api.Created{}, fmt.Errorf("server: %w", err)
	}
	s.log.Info("task rebuild", "source", t.TaskID, "task", sub.TaskID, "attempt", sub.AttemptID, "by", t.RequestedBy, "try", t.Try)
	s.watch(sub)
	return api.Created{TaskID: sub.TaskID, AttemptID: sub.AttemptID}, nil
}
