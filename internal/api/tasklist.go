package api

import (
	"context"
	"net/http"

	"underswell/internal/auth"
)

// listLimit bounds the task list.
const listLimit = 50

// TaskRow is one row of the task list: a task, its review state (running, judging, ...) and its Land's outcome. Console
// v2 S1a: also its label, its product's key and its decision's outcome (approved or rejected, empty without one), so
// that a decided row tells an approval from a rejection. Also its rebuild task, empty for none.
type TaskRow struct{ TaskID, CreatedAt, State, Landing, Label, Product, Decision, RebuiltAs string }

// recent is the task list: the newest tasks, at most listLimit, each with its review state.
func (h *handler) recent(ctx context.Context) ([]TaskRow, error) {
	// A database keeps the tasks of every project that the installation has served; the list shows the registered
	// project's alone.
	of := ""
	if h.project.FromVolume {
		of = h.project.Name
	}
	list, err := h.tasks.RecentTasks(ctx, of, listLimit)
	if err != nil {
		return nil, err
	}
	rows := []TaskRow{}
	for _, t := range list {
		v, err := h.candidateView(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		row := TaskRow{TaskID: t.ID, CreatedAt: stamp(t.CreatedAt), State: v.State, Landing: landingOutcome(v),
			Label: label(v.Instruction), Product: h.inst.productOf(v.ProductInput), RebuiltAs: v.RebuiltAs}
		if v.Decision != nil {
			row.Decision = Outcome(v.Decision.Action)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// list serves GET /api/tasks.
func (h *handler) list(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	rows, err := h.recent(r.Context())
	if err != nil {
		h.internal(w, "list tasks", err)
		return
	}
	out := []map[string]string{}
	for _, t := range rows {
		out = append(out, map[string]string{"task_id": t.TaskID, "created_at": t.CreatedAt, "state": t.State, "landing": t.Landing,
			"label": t.Label, "product": t.Product, "decision": t.Decision, "rebuilt_as": t.RebuiltAs, "display_state": t.DisplayState()})
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": out})
}

// RecentTasks is the task list of GET /api/tasks, for the console's new-task page.
func (c *Console) RecentTasks(ctx context.Context) ([]TaskRow, error) { return c.h.recent(ctx) }

// landingOutcome is a task row's Landing (journeys gap JM3): the outcome of the task decision's
// landing result, landed or refused, and empty when there is none.
func landingOutcome(v CandidateView) string {
	if v.Landing == nil {
		return ""
	}
	return v.Landing.Outcome
}
