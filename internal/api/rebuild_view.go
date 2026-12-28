package api

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/storage"
)

// Provenance is a rebuilt candidate's origin (lanes delivery B): the source task, attempt and final commit, the base it
// was made on, the head it was replayed onto by no model, the try, and the source's decision when it has one. A rebuilt
// candidate needs its own approval; the review shows this so that the approval, one action on the rebuild task's own
// decision route, names what it approves.
type Provenance struct {
	SourceTaskID      string
	SourceAttemptID   string
	SourceFinalCommit string
	OldBase           string
	NewBase           string
	Try               int
	SourceDecision    *storage.StoredDecision
}

// provenance reads the task's rebuild record and its source's decision; a task with no record has none (nil).
func (h *handler) provenance(ctx context.Context, taskID string) (*Provenance, error) {
	r, err := h.settled.RebuildOf(ctx, taskID)
	switch {
	case errors.Is(err, storage.ErrNoRebuild):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read rebuild record: %w", err)
	}
	p := &Provenance{SourceTaskID: r.SourceTaskID, SourceAttemptID: r.SourceAttemptID, SourceFinalCommit: r.SourceFinalCommit,
		OldBase: r.OldBase, NewBase: r.NewBase, Try: r.Try}
	d, err := h.settled.TaskDecision(ctx, r.SourceTaskID)
	switch {
	case err == nil:
		p.SourceDecision = &d
	case !errors.Is(err, storage.ErrNoDecision):
		return nil, fmt.Errorf("read the source's decision: %w", err)
	}
	return p, nil
}

// provenanceJSON is the projection's "rebuild" object.
func provenanceJSON(p Provenance) map[string]any {
	out := map[string]any{"source_task_id": p.SourceTaskID, "source_attempt_id": p.SourceAttemptID,
		"source_final_commit": p.SourceFinalCommit, "old_base": p.OldBase, "new_base": p.NewBase, "try": p.Try, "source_decision": nil}
	if p.SourceDecision != nil {
		out["source_decision"] = map[string]any{"id": p.SourceDecision.ID, "action": p.SourceDecision.Action}
	}
	return out
}
