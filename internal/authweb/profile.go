package authweb

// The profile (users design v3, sections 1, 2 and 4E): the signed-in person herself, and her own new password.

import (
	"context"
	"errors"
	"net"
	"net/http"

	"underswell/internal/auth"
)

func profileRoutes(h *handler) []Route {
	return []Route{
		{Method: http.MethodGet, Path: "/auth/profile", Auth: BrowserSession, Handle: h.profile},
		{Method: http.MethodPost, Path: "/auth/email", Auth: BrowserSession, ByWork: true, Handle: h.changeEmail},
		{Method: http.MethodPost, Path: "/auth/password", Auth: BrowserSession, ByWork: true, Handle: h.changePassword},
	}
}

func (h *handler) profile(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	m, err := h.svc.Profile(r.Context(), p)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	answer := map[string]any{"username": m.Username, "email": m.Email, "email_confirmed": m.Confirmed,
		"since": instant(m.Since), "first": m.First}
	if m.Pending != "" {
		answer["pending"] = map[string]string{"email": m.Pending, "mail": m.PendingMail}
	}
	writeJSON(w, http.StatusOK, answer)
}

// changeEmail takes her new address after her password. With mail it counts only when the link sent there is used;
// without, at once and not confirmed. No session ends.
func (h *handler) changeEmail(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var body struct{ Email, Password string }
	if err := decodeObject(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {email, password}")
		return
	}
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		refuse(w, http.StatusBadRequest, "unknown source")
		return
	}
	// not known whether mail is set: nothing changes, for without mail the address would count at once
	ready, err := h.mailReady(r.Context())
	if err != nil {
		refuse(w, http.StatusServiceUnavailable, linkUnchecked)
		return
	}
	if h.noPage(ready) {
		refuse(w, http.StatusConflict, unopened)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), mailWait)
	defer cancel()
	link, err := h.svc.ChangeEmail(ctx, p, []byte(body.Password), source, body.Email, ready)
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		refuse(w, http.StatusForbidden, wrongPassword)
	case err != nil:
		h.failed(w, r, err)
	case link.ID == "":
		writeJSON(w, http.StatusOK, map[string]string{})
	default:
		state := "waiting"
		if !h.mail.SendConfirmation(link.ID, link.Email, link.Key) {
			state = "not_sent"
		}
		writeJSON(w, http.StatusOK, map[string]string{"mail": state})
	}
}

// changePassword stores her new password and says how many tokens live: they are kept. A wrong current one is not an
// answer 401: 403, as where the password is asked again. A session that ended, or an account that was removed or
// changed, meanwhile is told as it is.
func (h *handler) changePassword(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var body struct{ Current, Password string }
	if err := decodeObject(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {current, password}")
		return
	}
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		refuse(w, http.StatusBadRequest, "unknown source")
		return
	}
	tokens, err := h.svc.ChangePassword(r.Context(), p, []byte(body.Current), []byte(body.Password), source)
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		refuse(w, http.StatusForbidden, wrongPassword)
	case err != nil:
		h.failed(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int{"tokens": tokens})
	}
}
