package api

import (
	"errors"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/storage"
)

func (h *modelHandler) rename(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	tell(w, did.Refused, "", "")
	var q struct{ Name, Nickname string }
	if err := decode(r, &q); err != nil {
		refuseBody(w, err, "the body is not a nickname")
		return
	}
	if !validNickname(q.Nickname) {
		refuseModel(w, http.StatusBadRequest, "invalid", "a nickname is 1 to 40 visible characters")
		return
	}
	row, err := h.writes.Rename(r.Context(), q.Name, q.Nickname)
	h.changed(w, "rename the model", q.Name, row, err)
}

// removeModel ends a name's row; one that is in use is refused with the places.
func (h *modelHandler) removeModel(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	tell(w, did.Refused, "", "")
	var q struct{ Name string }
	if err := decode(r, &q); err != nil {
		refuseBody(w, err, "the body is not a model's name")
		return
	}
	row, err := h.writes.Remove(r.Context(), q.Name, p.AccountID, h.Unit, h.Steps)
	if errors.Is(err, storage.ErrRemovedBefore) {
		tellModel(w, did.Already, q.Name)
		writeJSON(w, http.StatusOK, modelJSON(row))
		return
	}
	h.changed(w, "remove the model", q.Name, row, err)
}

func (h *modelHandler) changed(w http.ResponseWriter, what, name string, row storage.ModelRow, err error) {
	var use *storage.ModelInUseError
	switch {
	case errors.As(err, &use):
		roles := []map[string]string{}
		for _, k := range use.Roles {
			roles = append(roles, map[string]string{"product": k.Product, "role": k.Role})
		}
		writeJSON(w, http.StatusConflict, map[string]any{"error": use.Error(), "code": "in-use", "roles": roles,
			"task_count": use.Count, "tasks": append([]string{}, use.Tasks...), "unit": use.Unit})
	case errors.Is(err, storage.ErrUnknown):
		refuseModel(w, http.StatusNotFound, "unknown", "the list has no such model")
	case err != nil:
		h.internal(w, what, err)
	default:
		tellModel(w, did.Done, name)
		writeJSON(w, http.StatusOK, modelJSON(row))
	}
}
