package sequencer

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/engine"
	"underswell/internal/storage"
)

// next is the plan's next action (lanes delivery B): with two slots or more, the rebuild ports and the switch on, the
// plan's current try is rebuilt first when it is a passing candidate, not rejected and not landed, at a base that is
// not the newest landed commit, and an errored first rebuild is tried once more; else Next. A rebuild asked or still to
// ask later is a wait; a refused one stops the plan. The rebuilt candidate needs its own decision (368, C1).
func (s *Sequencer) next(ctx context.Context, p storage.StoredPlan, states []EntryState, landed []storage.LandedTask) (Action, error) {
	label, tr, ok := current(states)
	if s.rb == nil || s.cfg.Slots <= 1 || len(landed) == 0 || !ok {
		return Next(p.FinalCommit, states), nil
	}
	r, ok, err := s.rebuildOf(ctx, tr, landed)
	if err != nil || !ok {
		return Next(p.FinalCommit, states), err
	}
	r.CreatedBy = fmt.Sprintf("rebuild:plan:%s:%s:%d", p.ID, label, tr.Try)
	_, err = s.rb.engine.Rebuild(ctx, ctx, r)
	switch {
	case err == nil:
		fmt.Fprintln(s.cfg.Log, fmt.Sprintf("sequencer: plan %s entry %s try %d: rebuild %d of task %s", p.ID, label, tr.Try, r.Try, r.SourceTaskID))
		return Action{Kind: Wait}, nil
	case errors.Is(err, storage.ErrAttemptOpen), errors.Is(err, storage.ErrRebuildTried): // a busy slot or target; asked already
		return Action{Kind: Wait}, nil
	case errors.Is(err, engine.ErrNotStale), errors.Is(err, engine.ErrRebuildNotConfigured):
		return Next(p.FinalCommit, states), nil
	case errors.Is(err, engine.ErrNotRebuildable), errors.Is(err, storage.ErrRebuildRefused):
		return Action{Kind: Stop, Reason: fmt.Sprintf("%s try %d: rebuild refused: %v", label, tr.Try, err)}, nil
	}
	return Action{}, err
}
