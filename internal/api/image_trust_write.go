package api

import (
	"errors"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/auth"
	"underswell/internal/imagetrust"
)

func (h *trustHandler) list(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	all, err := h.svc.List(r.Context())
	if err != nil {
		h.internal(w, "list image trust", err)
		return
	}
	views := make([]map[string]any, 0, len(all))
	for _, s := range all {
		views = append(views, trustView(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": views})
}

// set trusts a host or changes its setting. The body: host, level, reason (optional), password (the account's,
// typed again), and the id and revision of the setting the page showed for the host ("" and 0 for none). The ask is checked before the password is, so a bad ask spends no attempt.
func (h *trustHandler) set(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var host, level, reason, password string
	var id *string
	var revision *int64
	err := decodeFields(r, map[string]any{"host": &host, "level": &level, "reason": &reason, "password": &password, "id": &id, "revision": &revision})
	if err != nil || password == "" || id == nil || revision == nil || *revision < 0 || (*id == "") != (*revision == 0) {
		refuse(w, http.StatusBadRequest, "the body is not an image trust setting with the password typed again and the id and revision shown")
		return
	}
	if err := imagetrust.Check(host, level, reason); err != nil {
		refuse(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if h.again(w, r, p, password) {
		got, err := h.svc.SetSeen(r.Context(), host, level, reason, seenOf(id, revision), trustActor(p))
		h.answer(w, "set image trust", got, err)
	}
}

// remove ends the setting of a host. The body: host, password, and the id and revision of the setting shown.
func (h *trustHandler) remove(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var host, password string
	var id *string
	var revision *int64
	err := decodeFields(r, map[string]any{"host": &host, "password": &password, "id": &id, "revision": &revision})
	if err != nil || password == "" || id == nil || *id == "" || revision == nil || *revision < 1 {
		refuse(w, http.StatusBadRequest, "the body is not a host with the password typed again and the id and revision shown")
		return
	}
	if err := imagetrust.CheckHost(host); err != nil {
		refuse(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if h.again(w, r, p, password) {
		got, err := h.svc.RemoveSeen(r.Context(), host, seenOf(id, revision), trustActor(p))
		if errors.Is(err, imagetrust.ErrNoSetting) {
			tell(w, did.Already, "", "") // it is not there: nothing was refused
		}
		h.answer(w, "remove image trust", got, err)
	}
}

// seenOf is the setting the page says it showed.
func seenOf(id *string, revision *int64) imagetrust.Seen {
	return imagetrust.Seen{ID: *id, Revision: *revision}
}
