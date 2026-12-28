package api

import (
	"net/http"
	"time"

	"underswell/internal/auth"
	"underswell/internal/vessel/wire"
)

// Package VR: the runner reads take any bearer, write nothing and never answer a token's secret or
// digest; registering and every token change stay CLI.

// clock is when a read is observed, in UTC.
func (v *vesselHandler) clock() time.Time {
	if v.now != nil {
		return v.now().UTC()
	}
	return time.Now().UTC()
}

// frame starts every runner read: when it was observed, the listener and the server instance.
func (v *vesselHandler) frame(w http.ResponseWriter, r *http.Request) (map[string]any, time.Time, bool) {
	at := v.clock()
	instance, err := v.admin.ServerInstance(r.Context())
	if err != nil {
		v.internal(w, "vessel instance", err)
		return nil, at, false
	}
	listener := map[string]any{"on": v.contacts != nil, "contact_known_since": nil}
	if v.contacts != nil {
		listener["contact_known_since"] = v.contacts.Since()
	}
	return map[string]any{"observed_at": at, "listener": listener, "server_instance_id": instance}, at, true
}

func (v *vesselHandler) runners(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	m, at, ok := v.frame(w, r)
	if !ok {
		return
	}
	list, err := v.admin.Runners(r.Context(), at)
	if err != nil {
		v.internal(w, "vessel runners", err)
		return
	}
	views := []map[string]any{}
	for _, x := range list {
		views = append(views, runnerView(x, v.contacts, at))
	}
	m["runners"] = views
	writeJSON(w, http.StatusOK, m)
}

func (v *vesselHandler) runner(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	id := r.PathValue("id")
	if !wire.IsUUID(id) {
		refuse(w, http.StatusNotFound, "not found")
		return
	}
	m, at, ok := v.frame(w, r)
	if !ok {
		return
	}
	x, tokens, found, err := v.admin.Runner(r.Context(), id, at)
	switch {
	case err != nil:
		v.internal(w, "vessel runner", err)
		return
	case !found:
		refuse(w, http.StatusNotFound, "not found")
		return
	}
	view, list := runnerView(x, v.contacts, at), []map[string]any{}
	for _, t := range tokens {
		state := "live"
		if t.RevokedAt != nil {
			state = "revoked"
		} else if !t.ExpiresAt.After(at) {
			state = "expired"
		}
		list = append(list, map[string]any{"token_id": t.ID, "created_at": t.CreatedAt, "expires_at": t.ExpiresAt, "revoked_at": t.RevokedAt, "state": state})
	}
	view["tokens"], m["runner"] = list, view
	writeJSON(w, http.StatusOK, m)
}
