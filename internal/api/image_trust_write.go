package api

import (
	"net/http"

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

// set trusts a host or changes its setting. The body: host, level, reason (optional) and password (the account's,
// typed again). The ask is checked before the password is, so a bad ask spends no attempt.
func (h *trustHandler) set(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var host, level, reason, password string
	err := decodeFields(r, map[string]any{"host": &host, "level": &level, "reason": &reason, "password": &password})
	if err != nil || password == "" {
		refuse(w, http.StatusBadRequest, "the body is not an image trust setting with the password typed again")
		return
	}
	if err := imagetrust.Check(host, level, reason); err != nil {
		refuse(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if h.again(w, r, p, password) {
		got, err := h.svc.Set(r.Context(), host, level, reason, trustActor(p))
		h.answer(w, "set image trust", got, err)
	}
}

// remove ends the setting of a host. The body: host and password.
func (h *trustHandler) remove(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var host, password string
	err := decodeFields(r, map[string]any{"host": &host, "password": &password})
	if err != nil || password == "" {
		refuse(w, http.StatusBadRequest, "the body is not a host with the password typed again")
		return
	}
	if err := imagetrust.CheckHost(host); err != nil {
		refuse(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if h.again(w, r, p, password) {
		got, err := h.svc.Remove(r.Context(), host, trustActor(p))
		h.answer(w, "remove image trust", got, err)
	}
}
