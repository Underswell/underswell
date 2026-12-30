package engine

import (
	"context"

	"underswell/internal/storage"
)

// storeWorkTask stores a work item's first task by the item's own statement, which the engine's store has. When the
// answer is lost, the item's tie says what happened; an attempt is never taken for this one because of its slot.
func (e *Engine) storeWorkTask(ctx context.Context, s Submission, nt storage.NewTask) (string, string, error) {
	if s.Entry != nil {
		return "", "", ErrTwoCreates
	}
	items, ok := e.cfg.Store.(WorkItems)
	if !ok {
		return "", "", ErrNoWorkItems
	}
	return e.storeWork(ctx, items, *s.Work, func() (string, string, error) {
		return items.CreateBosunTaskSeen(ctx, s.Work.At, s.Work.Item, nt, e.cfg.Instance, s.Work.Seen)
	})
}

// retryItems is the statement of the one more try; *storage.EngineStore has it.
type retryItems interface {
	RetryBosunTaskSeen(ctx context.Context, at storage.BosunPlace, item int64, t storage.NewTask, failedID, engineInstance string,
		seen storage.BosunSeen) (taskID, attemptID string, err error)
}

var _ retryItems = (*storage.EngineStore)(nil)

// storeRetryTask stores the one more try of a work item's failed first task, for what the caller saw.
func (e *Engine) storeRetryTask(ctx context.Context, s Submission, nt storage.NewTask, failedID string) (string, string, error) {
	if s.Entry != nil {
		return "", "", ErrTwoCreates
	}
	items, ok := e.cfg.Store.(WorkItems)
	retry, can := e.cfg.Store.(retryItems)
	if !ok || !can {
		return "", "", ErrNoWorkItems
	}
	w := *s.Work
	w.Retry = true
	return e.storeWork(ctx, items, w, func() (string, string, error) {
		return retry.RetryBosunTaskSeen(ctx, w.At, w.Item, nt, failedID, e.cfg.Instance, w.Seen)
	})
}

// storeWork does the create of a work item's task and settles what a lost answer left.
func (e *Engine) storeWork(ctx context.Context, items WorkItems, w BosunWork,
	create func() (string, string, error)) (string, string, error) {
	taskID, attemptID, err := create()
	if err != nil {
		if !workRefused(err) {
			err = e.settleTied(ctx, items, w, err)
		}
		return "", "", err
	}
	e.work.Store(taskID, true)
	return taskID, attemptID, nil
}
