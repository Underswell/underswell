package api

import (
	"errors"
	"io"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// rebuild is POST /api/tasks/{id}/rebuild (rebuild_port.go). It takes no body; its query may name try=2.
func (h *handler) rebuild(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	id, try := r.PathValue("id"), 1
	tell(w, did.Refused, did.TaskThing, id)
	switch q := r.URL.Query().Get("try"); {
	case !uuid.MatchString(id):
		refuse(w, http.StatusNotFound, "unknown task")
		return
	case q == "2":
		try = 2
	case q != "" && q != "1":
		refuse(w, http.StatusBadRequest, "try is 1 or 2")
		return
	}
	if body, err := io.ReadAll(r.Body); err != nil || len(body) != 0 {
		refuse(w, http.StatusBadRequest, "a rebuild takes no body")
		return
	}
	rb, ok := h.starter.(Rebuilds)
	if !ok {
		refuse(w, http.StatusServiceUnavailable, ErrRebuildNotConfigured.Error())
		return
	}
	created, err := rb.Rebuild(r.Context(), RebuildTask{TaskID: id, RequestedBy: p.AccountID, Try: try})
	switch {
	case errors.Is(err, storage.ErrTaskNotFound):
		refuse(w, http.StatusNotFound, "unknown task")
	case errors.Is(err, ErrRebuildNotConfigured):
		refuse(w, http.StatusServiceUnavailable, ErrRebuildNotConfigured.Error())
	case errors.Is(err, ErrLandBusy): // before a busy slot: it is one too
		refuse(w, http.StatusConflict, ErrLandBusy.Error())
	case errors.Is(err, storage.ErrAttemptOpen):
		refuse(w, http.StatusConflict, "an attempt is already open")
	case errors.Is(err, storage.ErrRebuildTried): // this very rebuild was asked before
		tell(w, did.Already, did.TaskThing, id)
		refuse(w, http.StatusConflict, rebuildRefusal(err))
	case errors.Is(err, ErrNotRebuildable), errors.Is(err, ErrNotStale), errors.Is(err, storage.ErrRebuildRefused):
		refuse(w, http.StatusConflict, rebuildRefusal(err))
	case err != nil:
		tell(w, did.Unknown, did.TaskThing, id)
		h.internal(w, "rebuild", err)
	default:
		tell(w, did.Accepted, did.TaskThing, id)
		writeJSON(w, http.StatusAccepted, map[string]string{"task_id": created.TaskID, "attempt_id": created.AttemptID})
	}
}
