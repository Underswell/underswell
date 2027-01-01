package authweb

// Links (users design v3, section 2): the password link somebody makes for another person, and the two public POSTs
// of a link's page. The key travels only in their bodies: never in a path, a query or the log.

import (
	"context"
	"errors"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authstate"
)

func linkRoutes(h *handler) []Route {
	return []Route{
		{Method: http.MethodPost, Path: "/auth/people/{id}/password-link", Auth: BrowserSession, ByWork: true, Handle: h.passwordLink},
		{Method: http.MethodPost, Path: "/auth/link", Auth: Public, NotAct: true, Handle: h.linkState},
		{Method: http.MethodPost, Path: "/auth/link/use", Auth: Public, ByWork: true, Handle: h.useLink},
	}
}

const (
	linkGone      = "this link no longer works"
	linkUnchecked = "it could not be checked, try again"
)

func (h *handler) passwordLink(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	id := r.PathValue("id")
	if !rowID.MatchString(id) {
		refuse(w, http.StatusNotFound, "no such person")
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
	link, err := h.svc.PasswordLink(r.Context(), p, id)
	h.madeLink(w, r, link, err)
}

// linkState says whether a key still works, for what, and for whom.
func (h *handler) linkState(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	var body struct{ Key string }
	if err := decodeObject(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {key}")
		return
	}
	state, err := h.svc.LinkState(r.Context(), body.Key)
	if err != nil {
		h.peopleFail(w, r, err, http.StatusServiceUnavailable, linkUnchecked)
		return
	}
	answer := map[string]string{"state": state.State, "purpose": state.Purpose, "username": state.Username}
	if state.State == "open" && state.Purpose == "invite" { // the page of an invitation says who, and into what
		if state.InvitedBy != "" {
			answer["invited_by"] = state.InvitedBy
		}
		if h.project != "" {
			answer["project"] = h.project
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

// useLink enters by an invitation or stores the password of a password link, and signs the person in. With TOTP on
// there is no session: she signs in with her code. A link of an address confirms it and signs nobody in.
func (h *handler) useLink(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	var body struct{ Key, Password string }
	if err := decodeObject(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {key, password}")
		return
	}
	var signed auth.SignedIn
	var addressTaken bool
	state, err := h.svc.LinkState(r.Context(), body.Key)
	switch {
	case err != nil:
	case state.Purpose == "email":
		h.confirmAddress(w, r, body.Key)
		return
	case state.Purpose == "invite":
		var entered auth.Entered
		entered, err = h.svc.Enter(r.Context(), body.Key, []byte(body.Password))
		signed, addressTaken = entered.SignedIn, entered.AddressTaken
		if err == nil {
			h.confirmAtEntry(r.Context(), entered.AccountID)
		}
	default: // a link of another purpose is refused there
		signed, err = h.svc.PasswordByLink(r.Context(), body.Key, []byte(body.Password))
	}
	switch {
	case errors.Is(err, authstate.ErrNoLink):
		refuse(w, http.StatusConflict, linkGone)
	case err != nil:
		h.peopleFail(w, r, err, http.StatusServiceUnavailable, linkUnchecked)
	default:
		answer := map[string]any{"username": signed.Username, "address_taken": addressTaken}
		if signed.Unopened != nil { // the link's work is stored: a success of its own, and she signs in
			h.log.Error("people internal error", "path", r.Pattern, "class", authstate.ErrClass(signed.Unopened))
			answer["stored"] = true
		}
		if signed.Token != "" {
			http.SetCookie(w, SessionCookie(r, signed.Token))
			answer["csrf"] = signed.CSRF
		}
		writeJSON(w, http.StatusOK, answer)
	}
}

// confirmAddress uses the link mailed to a new address, and tells the confirmed one it replaced.
func (h *handler) confirmAddress(w http.ResponseWriter, r *http.Request, key string) {
	done, err := h.svc.ConfirmEmail(r.Context(), key)
	switch {
	case errors.Is(err, authstate.ErrNoLink):
		refuse(w, http.StatusConflict, linkGone)
	case errors.Is(err, authstate.ErrAddressTaken):
		h.failed(w, r, err)
	case err != nil:
		h.peopleFail(w, r, err, http.StatusServiceUnavailable, linkUnchecked)
	default:
		h.tellFormerAddress(r.Context(), done)
		writeJSON(w, http.StatusOK, map[string]any{"username": done.Username, "confirmed": true})
	}
}

// tellFormerAddress tells the confirmed address that was replaced. The change is stored, so a browser that left does
// not stop it.
func (h *handler) tellFormerAddress(ctx context.Context, done auth.Confirmed) {
	if done.Former == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailWait)
	defer cancel()
	if ready, _ := h.mailReady(ctx); ready {
		h.mail.TellFormerAddress(done.Former, done.Username)
	}
}

// confirmAtEntry mails the link that confirms the address a person entered with. She is in already, so what fails is
// only logged.
func (h *handler) confirmAtEntry(ctx context.Context, accountID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailWait)
	defer cancel()
	if ready, _ := h.mailReady(ctx); !ready || h.noPage(ready) {
		return
	}
	link, err := h.svc.AskConfirmation(ctx, accountID)
	if err != nil {
		h.log.Error("people internal error", "class", authstate.ErrClass(err))
		return
	}
	if link.Email != "" {
		h.mail.SendConfirmation(link.ID, link.Email, link.Key)
	}
}
