package sequencer

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/engine"
	"underswell/internal/storage"
)

// candidate is a lane's next create: the lane's oldest open plan, its entries and the action.
type candidate struct {
	plan    storage.StoredPlan
	entries []Entry
	action  Action
}

// create makes one create (lanes A): order is the lanes by their oldest open plan, heads the lanes' next creates,
// nil for a lane that waits; the first lane after the last create's that may create goes. Its base is the newest
// landed commit, the previous entry's Land when no other lane landed since, so alternating lanes do not stop each
// other.
func (s *Sequencer) create(ctx context.Context, landed []storage.LandedTask, heads map[string]*candidate, order []string) error {
	start, lane, c := 0, "", (*candidate)(nil)
	for i := range order {
		if order[i] == s.last {
			start = i + 1
		}
	}
	for i := range order {
		if lane = order[(start+i)%len(order)]; heads[lane] != nil {
			c = heads[lane]
			break
		}
	}
	if c == nil {
		return nil
	}
	submission := s.cfg.Project
	submission.BaseCommit = c.action.Base
	if len(landed) > 0 {
		newest, err := s.cfg.Reads.LandingResult(ctx, landed[len(landed)-1].DecisionID)
		if err != nil {
			return err
		}
		submission.BaseCommit = newest.FinalCommit
	}
	for _, entry := range c.entries {
		if entry.Label == c.action.Entry {
			submission.Instruction, submission.ProductInput = entry.Instruction, entry.Input
			break
		}
	}
	submission.CreatedBy = fmt.Sprintf("plan:%s:%s:%d", c.plan.ID, c.action.Entry, c.action.Try)
	submission.Entry = &storage.PlanEntry{PlanID: c.plan.ID, Entry: c.action.Entry, Try: c.action.Try}
	_, err := s.cfg.Engine.Submit(ctx, ctx, submission)
	if err == nil {
		s.last = lane
	}
	if err == nil && c.action.Reason != "" { // lanes B, R4: the new try names the conflicted paths
		fmt.Fprintln(s.cfg.Log, fmt.Sprintf("sequencer: plan %s entry %s try %d at %s with the model: %s", c.plan.ID, c.action.Entry, c.action.Try, submission.BaseCommit, c.action.Reason))
	}
	if err == nil || errors.Is(err, storage.ErrAttemptOpen) || errors.Is(err, storage.ErrSwitchOff) || errors.Is(err, storage.ErrEntryExists) {
		return nil
	}
	reason := err.Error()
	if errors.Is(err, engine.ErrStaleTarget) {
		reason = "main moved"
	}
	return s.cfg.Store.EndPlan(ctx, c.plan.ID, "stopped", reason)
}
