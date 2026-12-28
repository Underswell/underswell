package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/storage"
)

// RebuildRequest asks for a rebuild of a task's candidate at the target's current head.
type RebuildRequest struct {
	SourceTaskID string
	CreatedBy    string // the account, or the sequencer's entry, that asks
	Try          int    // 1, or 2 after an errored first try at the same head (017)
}

// Rebuild creates the rebuild task of a stale candidate and runs its attempt in the background with the context run,
// as Submit does [locking]: the source is checked first; then, on an execution slot and under Land's exclusion from
// the target read to the create, the head is read and the task, its record and its attempt are created in one
// transaction (017 binds the record) [storage-tx]. The rebuilt candidate needs its own decision (368, C1).
func (e *Engine) Rebuild(ctx, run context.Context, r RebuildRequest) (Submitted, error) {
	if e.cfg.Rebuilds.Store == nil || e.cfg.Targets == nil {
		return Submitted{}, fmt.Errorf("engine: %w", ErrRebuildNotConfigured)
	}
	if r.SourceTaskID == "" || r.CreatedBy == "" || r.Try < 1 || r.Try > 2 {
		return Submitted{}, errors.New("engine: incomplete rebuild request")
	}
	src, err := e.sourceOf(ctx, r.SourceTaskID)
	if err != nil {
		return Submitted{}, err
	}
	t := src.task
	hold, err := e.begin(ctx)
	if err != nil {
		return Submitted{}, err
	}
	sub := Submission{ProjectVolume: t.Target.Repository, TargetRef: t.Target.Ref}
	unhold, err := e.holdTarget(sub)
	if err != nil {
		hold.release()
		return Submitted{}, err
	}
	head, err := e.rebuildHead(ctx, sub, src)
	if err != nil {
		unhold()
		hold.release()
		return Submitted{}, err
	}
	nt := storage.NewTask{Project: t.Project, BaseCommit: head, Instruction: t.Instruction, CreatedBy: r.CreatedBy, Target: t.Target, ProductInput: t.ProductInput, Slot: hold.n}
	taskID, attemptID, err := e.cfg.Rebuilds.Store.CreateRebuildAndOpenAttempt(ctx, storage.NewRebuild{Task: nt, SourceTaskID: t.ID,
		SourceAttemptID: src.final.attempt, SourceFinalCommit: src.final.final, OldBase: t.BaseCommit, Try: r.Try}, e.cfg.Instance)
	unhold()
	if err != nil {
		hold.release()
		return Submitted{}, fmt.Errorf("engine: create the rebuild: %w", err)
	}
	final := src.final
	a := &attempt{id: attemptID, step: 1, prod: src.prod, task: Task{ID: taskID, ProjectVolume: sub.ProjectVolume, TargetRef: sub.TargetRef,
		BaseCommit: head, Instruction: t.Instruction, ProductInput: t.ProductInput, Landing: true, base: head, slot: hold.n, rebuild: &final}}
	return e.background(run, a, hold), nil
}
