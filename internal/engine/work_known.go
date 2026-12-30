package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"underswell/internal/storage"
)

// Bosun: a create whose answer was lost is settled by the item's tie, and the loop may ask whether the engine
// knows a task.

// ErrWorkUnknown: the work item's task may be stored and it is not settled yet. Its slot stays taken until
// SettleLost, or the recovery at the next start, has closed it.
var ErrWorkUnknown = storage.ErrBosunStartUnsettled

const lostReason = "the submission's answer was lost"

// errAnswerLost marks a create whose answer was lost and that launches nothing.
var errAnswerLost = errors.New("the answer of the create was lost")

// workRefused says that the store itself refused: nothing was written.
func workRefused(err error) bool {
	return slices.ContainsFunc([]error{storage.ErrBosunHeld, storage.ErrBosunItemTried, storage.ErrBosunItemEnded,
		storage.ErrBosunNoItem, storage.ErrAttemptOpen, storage.ErrBosunChanged, storage.ErrNoAssignmentEntry,
		storage.ErrNoSlot}, func(no error) bool { return errors.Is(err, no) })
}

// settleTied ends what a lost answer left. The item's tie is read under the creation's lock: none is the original
// error; a task that is open and not dispatched here is settled as errored. A read or a settlement that fails is
// ErrWorkUnknown. The request's context may be the thing that ended.
func (e *Engine) settleTied(ctx context.Context, items WorkItems, w BosunWork, lost error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	unknown := func(why error) error { return fmt.Errorf("%w: %w; then: %v", ErrWorkUnknown, lost, why) }
	kind := "first"
	if w.Retry {
		kind = "retry"
	}
	taskID, attemptID, tied, err := items.BosunTied(ctx, w.At, w.Item, kind)
	if err != nil {
		return unknown(err)
	}
	gone := fmt.Errorf("%w: %w", errAnswerLost, lost)
	if _, live := e.work.Load(taskID); !tied || live {
		return gone
	}
	settled, err := e.Knows(ctx, taskID)
	if err != nil {
		return unknown(err)
	}
	if !settled {
		st := storage.Settlement{AttemptID: attemptID, TaskID: taskID, Model: e.orphanModel(ctx, attemptID),
			Status: "errored", Reason: lostReason}
		if err := e.cfg.Store.Settle(ctx, st); err != nil {
			return unknown(err)
		}
	}
	return fmt.Errorf("%w: %w", storage.ErrBosunStartClosed, gone)
}

// lostWork is a create that is not settled, with the slot that it holds.
type lostWork struct {
	work BosunWork
	slot *slot
}

// workTasks holds the ids of the work items' tasks whose workflow runs here, and the creates that are not settled.
type workTasks struct {
	sync.Map
	mu   sync.Mutex
	lost []lostWork
}

// keepLost takes the slot over. The slot stays taken; Close does not wait for it.
func (e *Engine) keepLost(w BosunWork, s *slot) {
	s.left.Do(e.leave)
	e.work.mu.Lock()
	defer e.work.mu.Unlock()
	e.work.lost = append(e.work.lost, lostWork{w, s})
}

// SettleLost tries every create that is not settled again, frees the slot of each that is, and returns the items of
// the place whose task it closed. A freed slot wakes the sequencer.
func (e *Engine) SettleLost(ctx context.Context, at storage.BosunPlace) (closed []int64, err error) {
	closed, freed, err := e.settleKept(ctx, at)
	if freed {
		e.wake()
	}
	return closed, err
}

func (e *Engine) settleKept(ctx context.Context, at storage.BosunPlace) (closed []int64, freed bool, err error) {
	items, ok := e.cfg.Store.(WorkItems)
	e.work.mu.Lock()
	defer e.work.mu.Unlock()
	if !ok {
		return nil, false, nil // no work item was ever stored
	}
	var failed []error
	e.work.lost = slices.DeleteFunc(e.work.lost, func(l lostWork) bool {
		err := e.settleTied(ctx, items, l.work, errors.New(lostReason))
		if errors.Is(err, ErrWorkUnknown) {
			failed = append(failed, err)
			return false
		}
		if errors.Is(err, storage.ErrBosunStartClosed) && l.work.At == at {
			closed = append(closed, l.work.Item)
		}
		l.slot.free()
		freed = true
		return true
	})
	return closed, freed, errors.Join(failed...)
}

// Knows says whether the task of a work item is one whose workflow runs here or one that has no open attempt.
func (e *Engine) Knows(ctx context.Context, taskID string) (bool, error) {
	if _, ok := e.work.Load(taskID); ok {
		return true, nil
	}
	open, err := e.cfg.Attempts.OpenAttempts(ctx)
	if err != nil {
		return false, fmt.Errorf("engine: read the open attempts: %w", err)
	}
	return !slices.ContainsFunc(open, func(o OpenAttempt) bool { return o.TaskID == taskID }), nil
}

// Runs says whether the task's workflow runs here, also between two of its attempts, for the workflows that are
// tracked: those of Continue and of Bosun's own creates and retries. A task started another way is not told.
func (e *Engine) Runs(taskID string) bool {
	_, ok := e.work.Load(taskID)
	return ok
}
