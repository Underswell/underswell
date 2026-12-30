package engine

import (
	"context"
	"fmt"

	"underswell/internal/position"
)

// Continue is the explicit run of an existing task: the only way an interrupted task goes on. Under
// the engine lock it derives the task's position from its settled attempts and verdicts; a task that
// is not interrupted after a passing phase (fresh, failed, complete, or waiting for its verdict) is
// refused with ErrNotRunnable before the store is asked. Otherwise it opens the one attempt of the
// unique next phase, returns its id at once and runs the rest of the workflow in the background with
// the context run, as Submit does. The phase starts from its predecessor's transfer and is bound to
// its verdict before its agent starts: a missing or changed artifact settles it errored and no model
// runs. This is not a retry: no phase that has run ever runs again. The refusal is a StateRefusal: a
// failed task of an open product is run again as a new task by Again (again.go).
func (e *Engine) Continue(ctx, run context.Context, task Task) (Submitted, error) {
	p, hold, err := e.beginTask(ctx, task)
	if err != nil {
		return Submitted{}, err
	}
	pos, phases, err := e.position(ctx, task.ID, len(p.Workflow))
	if err != nil {
		hold.release()
		return Submitted{}, err
	}
	if pos.State != position.Interrupted {
		hold.release()
		return Submitted{}, &StateRefusal{State: pos.State, Open: p.Open, err: fmt.Errorf("engine: task %s is %s after %d steps (%s): %w", task.ID, pos.State, pos.Done, pos.Reason, ErrNotRunnable)}
	}
	if task.Landing {
		// The continued task carries no base; its final review needs the recorded one.
		if task.base, err = e.cfg.VerdictReads.TaskBase(ctx, task.ID); err != nil {
			hold.release()
			return Submitted{}, fmt.Errorf("engine: task %s: read its base commit: %w", task.ID, err)
		}
	}
	task.slot = hold.n
	a, err := e.openPhase(ctx, task, pos, phases)
	if err != nil {
		hold.release()
		return Submitted{}, err
	}
	e.work.Store(task.ID, true) // Runs; background removes it
	return e.background(run, a, hold), nil
}
