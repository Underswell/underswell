package authweb

// Invitations (users design v3, sections 1, 2 and 4A): invite, replace and cancel. Who makes a link is asked her own
// password first. The key of a link is answered once, to who made it; the page builds the address, with the key
// after #link=.

import (
	"net/http"

	"underswell/internal/auth"
)

func invitationRoutes(h *handler) []Route {
	return []Route{
		{Method: http.MethodPost, Path: "/auth/invitations", Auth: BrowserSession, ByWork: true, Handle: h.invite},
		{Method: http.MethodPost, Path: "/auth/invitations/{id}/replace", Auth: BrowserSession, ByWork: true, Handle: h.reinvite},
		{Method: http.MethodPost, Path: "/auth/invitations/{id}/cancel", Auth: BrowserSession, ByWork: true, Handle: h.cancelInvitation},
	}
}

// madeLink answers a new link, or the refusal.
func (h *handler) madeLink(w http.ResponseWriter, r *http.Request, link auth.Link, err error) {
	if err != nil {
		h.failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": link.ID, "key": link.Key})
}

// madeInvitation queues the mail of an invitation that waits for one, and answers the link all the same.
func (h *handler) madeInvitation(w http.ResponseWriter, r *http.Request, p auth.Principal, link auth.Link, err error) {
	if err != nil || link.Email == "" {
		h.madeLink(w, r, link, err)
		return
	}
	state := "waiting"
	if !h.mail.SendInvitation(link.ID, link.Email, p.Username, link.Key) {
		state = "not_sent"
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": link.ID, "key": link.Key, "mail": state})
}

func (h *handler) invite(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var body struct{ Username, Email, Password string }
	if err := decodeObject(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {username, email, password}")
		return
	}
	if !h.reentered(w, r, p, body.Password) {
		return
	}
	link, err := h.svc.Invite(r.Context(), p, body.Username, body.Email, h.mailForLink(r.Context()))
	h.madeInvitation(w, r, p, link, err)
}

// invitationID is the path's id, or the answer that there is no such invitation.
func (h *handler) invitationID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !rowID.MatchString(id) {
		refuse(w, http.StatusNotFound, "no such invitation")
		return "", false
	}
	return id, true
}

func (h *handler) reinvite(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	id, ok := h.invitationID(w, r)
	if !ok {
		return
	}
	var body struct{ Password string }
	if err := decodeObject(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {password}")
		return
	}
	if !h.reentered(w, r, p, body.Password) {
		return
	}
	link, err := h.svc.Reinvite(r.Context(), p, id, h.mailForLink(r.Context()))
	h.madeInvitation(w, r, p, link, err)
}

func (h *handler) cancelInvitation(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	id, ok := h.invitationID(w, r)
	if !ok {
		return
	}
	if err := decodeObject(r, &struct{}{}); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {}")
		return
	}
	if err := h.svc.CancelInvitation(r.Context(), p, id); err != nil {
		h.failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
