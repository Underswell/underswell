package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// taskView is the shared task lookup for the console and the JSON route.
func (h *handler) taskView(ctx context.Context, id string) (TaskView, error) {
	if !uuid.MatchString(id) {
		return TaskView{}, ErrUnknown
	}
	t, err := h.tasks.Task(ctx, id)
	if errors.Is(err, storage.ErrTaskNotFound) {
		return TaskView{}, ErrUnknown
	}
	if err != nil {
		return TaskView{}, err
	}
	return TaskView{ID: t.ID, Project: t.Project, BaseCommit: t.BaseCommit, Instruction: t.Instruction, CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt,
		ProductInput: t.ProductInput, Target: t.Target}, nil
}

func (h *handler) task(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	t, err := h.taskView(r.Context(), r.PathValue("id"))
	var open, plan any
	if err == nil {
		open, plan, err = h.taskWhere(r.Context(), t.ID)
	}
	var rebuiltAs string
	if err == nil {
		rebuiltAs, err = h.rebuiltAs(r.Context(), t.ID)
	}
	switch {
	case errors.Is(err, ErrUnknown):
		refuse(w, http.StatusNotFound, "unknown task")
	case err != nil:
		h.internal(w, "read task", err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{
			"id": t.ID, "project": t.Project, "base_commit": t.BaseCommit, "instruction": t.Instruction,
			"created_by": t.CreatedBy, "created_at": stamp(t.CreatedAt),
			"product": h.inst.productOf(t.ProductInput), "product_input": inputJSON(t.ProductInput), "target": targetJSON(t.Target),
			"open_attempt": open, "plan": plan, "rebuilt_as": rebuiltAsJSON(rebuiltAs),
		})
	}
}

// taskWhere is where a task stands (console v2 S3c): its open attempt with its slot, and the plan entry try that
// created it; null for none.
func (h *handler) taskWhere(ctx context.Context, id string) (open, plan any, err error) {
	switch p, err := h.progress.OpenAttempt(ctx, id); {
	case err == nil:
		open = map[string]any{"attempt_id": p.ID, "phase": p.Phase, "started_at": stamp(p.StartedAt), "slot": p.Slot}
	case !errors.Is(err, storage.ErrUnknown):
		return nil, nil, fmt.Errorf("read the open attempt: %w", err)
	}
	switch e, err := h.settled.TaskPlanEntry(ctx, id); {
	case err == nil:
		plan = map[string]any{"plan_id": e.PlanID, "plan_path": e.PlanPath, "entry": e.Entry, "try": e.Try}
	case !errors.Is(err, storage.ErrNoPlanEntry):
		return nil, nil, fmt.Errorf("read the plan entry: %w", err)
	}
	return open, plan, nil
}

// inputJSON is a stored product input as the JSON it is, or null for none.
func inputJSON(in []byte) any {
	if len(in) == 0 || !json.Valid(in) {
		return nil
	}
	return json.RawMessage(in)
}

// targetJSON is a task's landing target, or null for a task with none.
func targetJSON(t storage.Target) any {
	if t == (storage.Target{}) {
		return nil
	}
	return map[string]string{"repository": t.Repository, "ref": t.Ref}
}
