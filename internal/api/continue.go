package api

import (
	"errors"
	"io"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// runTask is POST /api/tasks/{id}/runs, the explicit run of an existing task: the only way an
// interrupted workflow goes on. It takes no body. It reads the stored task and asks the engine to
// continue it; the engine derives the next phase under its lock and refuses a task that may not
// run. A 202 carries the task and the opened attempt, whose progress the run view shows. A failed
// task of the open mode is run again as a new task: the 202 then carries the NEW task_id
// (firm-tasks P3).
func (h *handler) runTask(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	id := r.PathValue("id")
	tell(w, did.Refused, did.TaskThing, id)
	if !uuid.MatchString(id) {
		refuse(w, http.StatusNotFound, "unknown task")
		return
	}
	if body, err := io.ReadAll(r.Body); err != nil || len(body) != 0 {
		refuse(w, http.StatusBadRequest, "an explicit run takes no body")
		return
	}
	t, err := h.tasks.Task(r.Context(), id)
	switch {
	case errors.Is(err, storage.ErrTaskNotFound):
		refuse(w, http.StatusNotFound, "unknown task")
		return
	case err != nil:
		h.internal(w, "read task", err)
		return
	}
	created, err := h.starter.Continue(r.Context(), ContinueTask{TaskID: t.ID, Instruction: t.Instruction, RunBy: p.AccountID, ProductInput: t.ProductInput, Landing: t.Target != (storage.Target{}), BaseCommit: t.BaseCommit})
	var again *storage.RunAgainError
	var at NotRunnableAs
	switch {
	case errors.Is(err, ErrLandBusy): // before a busy slot, as create does
		conflict(w, "land-busy", ErrLandBusy.Error())
	case errors.Is(err, storage.ErrAttemptOpen):
		refuse(w, http.StatusConflict, "an attempt is already open")
	case errors.As(err, &again):
		refuse(w, http.StatusConflict, again.Error())
	case errors.Is(err, storage.ErrOtherProject):
		refuse(w, http.StatusConflict, storage.ErrOtherProject.Error())
	case errors.Is(err, storage.ErrPlanRunning):
		refuse(w, http.StatusConflict, storage.ErrPlanRunning.Error())
	case errors.Is(err, ErrStaleTarget): // as create answers it
		conflict(w, "stale-target", "base_commit is not the commit of the project's target ref")
	case errors.Is(err, ErrUnexpectedMetadata):
		conflict(w, "unexpected-metadata", "the project repository holds unexpected metadata; the engine log names it")
	case errors.As(err, &at):
		refuse(w, http.StatusConflict, at.Error())
	case errors.Is(err, ErrNotRunnable):
		refuse(w, http.StatusConflict, "the task has no step to start")
	case errors.Is(err, storage.ErrTaskDecided):
		refuse(w, http.StatusConflict, "the task has a decision")
	case err != nil:
		tell(w, did.Unknown, did.TaskThing, id)
		h.internal(w, "run task", err)
	default:
		tell(w, did.Accepted, did.TaskThing, id)
		writeJSON(w, http.StatusAccepted, map[string]string{"task_id": created.TaskID, "attempt_id": created.AttemptID})
	}
}
