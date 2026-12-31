package api

import (
	"errors"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/auth"
	"underswell/internal/exclusions"
	"underswell/internal/storage"
)

// change stores one revision. The body: action (add, remove or clear), packages (add and remove), reason (optional) and project
// (optional: it must be this server's); and, for clear alone, revision: the one the page showed (0 for none). The ask is checked by the service before anything is stored.
func (h *exclusionsHandler) change(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var action, reason, project string
	var packages []string
	var revision *int64
	err := decodeFields(r, map[string]any{"action": &action, "packages": &packages, "reason": &reason, "project": &project, "revision": &revision})
	if err != nil || action != "add" && action != "remove" && action != "clear" || action == "clear" && len(packages) != 0 ||
		(action == "clear") != (revision != nil) || revision != nil && *revision < 0 {
		refuse(w, http.StatusBadRequest, "the body is not an exclusions change: an action of add, remove or clear, packages for add and remove, the revision shown for clear")
		return
	}
	if project != "" && project != h.project.Name {
		refuse(w, http.StatusUnprocessableEntity, "this server's project is "+h.project.Name)
		return
	}
	by := exclusions.Actor{AccountID: p.AccountID, Via: "session", Owner: p.Person()}
	var got exclusions.Setting
	switch action {
	case "add":
		got, err = h.svc.Add(r.Context(), h.project.Name, packages, reason, by)
	case "remove":
		got, err = h.svc.Remove(r.Context(), h.project.Name, packages, reason, by)
	default:
		got, err = h.svc.ClearSeen(r.Context(), h.project.Name, *revision, reason, by)
	}
	switch {
	case err == nil:
		if got.Changed {
			tell(w, did.Done, "", "")
		} else {
			tell(w, did.Already, "", "")
		}
		writeJSON(w, http.StatusOK, exclusionsJSON(got))
	case errors.Is(err, storage.ErrExclusionsMoved):
		refuse(w, http.StatusConflict, "the project exclusions moved: read them again")
	case errors.Is(err, exclusions.ErrNotOwner):
		refuse(w, http.StatusForbidden, err.Error())
	case errors.Is(err, exclusions.ErrNoneExcluded):
		tell(w, did.Already, "", "") // nothing of what was asked is out: it is so
		refuse(w, http.StatusNotFound, err.Error())
	case errors.Is(err, exclusions.ErrNotExcluded):
		refuse(w, http.StatusNotFound, err.Error())
	case errors.Is(err, storage.ErrExclusionsRefused), errors.Is(err, exclusions.ErrNoName), errors.Is(err, exclusions.ErrReason), errors.Is(err, exclusions.ErrTooMany):
		refuse(w, http.StatusUnprocessableEntity, err.Error())
	default:
		h.internal(w, "store the project exclusions", err)
	}
}
