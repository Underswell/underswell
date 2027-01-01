package authweb

// "I forgot" (users design v3, section 2): the same answer, in the same time, whatever the name. It says only whether
// this installation sends mail; the name is looked at afterwards, in the background.

import (
	"context"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authstate"
)

func forgotRoutes(h *handler) []Route {
	return []Route{{Method: http.MethodPost, Path: "/auth/forgot", Auth: Public, ByWork: true, Handle: h.forgot}}
}

func (h *handler) forgot(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	var body struct{ Username string }
	if err := decodeObject(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {username}")
		return
	}
	ready, err := h.mailReady(r.Context())
	if err != nil {
		refuse(w, http.StatusServiceUnavailable, linkUnchecked)
		return
	}
	if h.noPage(ready) { // the same for every name
		refuse(w, http.StatusConflict, unopened)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"mail": ready})
	if !ready {
		return
	}
	h.mail.Later(func(ctx context.Context) {
		link, err := h.svc.Forgot(ctx, body.Username)
		if err != nil {
			h.log.Error("forgot internal error", "class", authstate.ErrClass(err))
			return
		}
		if link.Email != "" {
			h.mail.SendPassword(link.ID, link.Email, link.Key)
		}
	})
}
