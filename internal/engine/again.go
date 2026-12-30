package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/position"
	"underswell/internal/product"
	"underswell/internal/storage"
)

// StateRefusal is Continue's refusal of a task that is not interrupted, with the state it found.
type StateRefusal struct {
	State position.State
	Open  bool
	err   error
}

func (r *StateRefusal) Error() string { return r.err.Error() }
func (r *StateRefusal) Unwrap() error { return r.err }

// againStore is the store's one transaction of a run again. It is asked of Config.Store, which in a server is the
// storage.EngineStore.
type againStore interface {
	CreateAgainAndOpenAttempt(ctx context.Context, t storage.NewTask, failedID, engineInstance string) (taskID, attemptID string, err error)
}

var _ againStore = (*storage.EngineStore)(nil)

// Again runs the failed task failedID of an open product again, as a NEW task made from s (firm-tasks P3): s carries
// the failed task's instruction and input, the project as it is configured now, and as BaseCommit the failed task's
// base (the base the target's head is read from; a host project's own base). It takes the engine's slot and then the
// target's hold, as Submit does; the store then locks the failed task's row. The failed task is not changed. With
// s.Work the new task is the work item's one more try: tied to the item in the store's transaction.
func (e *Engine) Again(ctx, run context.Context, failedID string, s Submission) (Submitted, error) {
	if err := e.check(s); err != nil {
		return Submitted{}, err
	}
	store, ok := e.cfg.Store.(againStore)
	if !ok {
		return Submitted{}, errors.New("engine: the store cannot run a task again")
	}
	p, hold, err := e.beginTask(ctx, Task{ProductInput: s.ProductInput})
	if err != nil {
		return Submitted{}, err
	}
	// Given back at every end, also a panic; the slot passes to the workflow when it starts.
	started := false
	defer func() {
		if !started {
			hold.release()
		}
	}()
	taskID, attemptID, base, err := e.createAgain(ctx, store, failedID, p, hold.n, s)
	if err != nil {
		if errors.Is(err, ErrWorkUnknown) {
			w := *s.Work
			w.Retry = true
			e.keepLost(w, hold)
			started = true
		}
		if errors.Is(err, errAnswerLost) { // nothing runs: the slot is free before the wake
			hold.release()
			started = true
			e.wake()
		}
		return Submitted{}, fmt.Errorf("engine: run task %s again: %w", failedID, err)
	}
	a := &attempt{id: attemptID, step: 1, task: Task{ID: taskID, ProjectDir: s.ProjectDir, ProjectVolume: s.ProjectVolume, TargetRef: s.TargetRef, BaseCommit: base, Instruction: s.Instruction, ProductInput: s.ProductInput, Landing: s.fromVolume(), base: base, slot: hold.n, project: s.Project}, prod: p}
	sub := e.background(run, a, hold)
	started = true
	return sub, nil
}

// createAgain is Again's part under the target's hold: the position derived again, the owner decision, the target's
// present head and the store's transaction. It returns the new task's base too. The decision is read through the
// settled reader, before the transaction: the engine's role has no right on owner_decisions, and a decision needs a
// final attempt that passed, which a failed task does not have.
func (e *Engine) createAgain(ctx context.Context, store againStore, failedID string, p product.Product, slot int, s Submission) (taskID, attemptID, base string, err error) {
	unhold, err := e.holdTarget(s)
	if err != nil {
		return "", "", "", err
	}
	defer unhold()
	pos, _, err := e.position(ctx, failedID, len(p.Workflow))
	if err != nil {
		return "", "", "", err
	}
	if pos.State != position.Failed || !p.Open {
		return "", "", "", ErrNotRunnable
	}
	switch _, err := e.cfg.VerdictReads.TaskDecision(ctx, failedID); {
	case err == nil:
		return "", "", "", storage.ErrTaskDecided
	case !errors.Is(err, storage.ErrNoDecision):
		return "", "", "", fmt.Errorf("read the decision: %w", err)
	}
	if s.fromVolume() {
		head, err := e.cfg.Targets.ReadTarget(ctx, s.ProjectVolume, s.TargetRef, s.BaseCommit)
		switch {
		case e.logMetadata(err, "run again of "+failedID):
			return "", "", "", ErrUnexpectedMetadata
		case err != nil:
			return "", "", "", fmt.Errorf("%w: the target read failed: %v", ErrStaleTarget, err)
		}
		s.BaseCommit = head
		if err := e.readTarget(ctx, s); err != nil { // the new base, checked as Submit checks one
			return "", "", "", err
		}
	}
	nt, err := e.firstTask(s, slot) // the present model assignment's key of step 1
	if err != nil {
		return "", "", "", err
	}
	if s.Work != nil {
		taskID, attemptID, err = e.storeRetryTask(ctx, s, nt, failedID)
		return taskID, attemptID, s.BaseCommit, err
	}
	taskID, attemptID, err = store.CreateAgainAndOpenAttempt(ctx, nt, failedID, e.cfg.Instance)
	return taskID, attemptID, s.BaseCommit, err
}
