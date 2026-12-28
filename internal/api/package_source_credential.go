package api

import (
	"errors"
	"net"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/pkgsource"
)

// credential writes a source's credential. The credential is checked, then the password typed again
// (auth.Service.Reenter, under the sign-in limit), and only then the value goes to the service, which writes it to
// the source's file. The answer is the source's view (credential_set, set_at, set_by), never the value; no part of
// the body is logged or echoed. The body: revision (the one it replaces), password (the account's, typed again),
// kind (none clears), username (basic) and secret.
func (h *sourcesHandler) credential(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var revision int64
	var password, secret string
	c := pkgsource.Credential{}
	err := decodeFields(r, map[string]any{"revision": &revision, "password": &password, "kind": &c.Kind, "username": &c.Username, "secret": &secret})
	if err != nil || revision < 1 || !uuid.MatchString(r.PathValue("id")) {
		refuse(w, http.StatusBadRequest, "the body is not a credential request with the revision it replaces")
		return
	}
	if secret != "" {
		c.Secret = []byte(secret)
	}
	defer c.Wipe()
	if !h.checked(w, c.Check()) {
		return
	}
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		source = r.RemoteAddr
	}
	switch err := h.reenter.Reenter(r.Context(), p, []byte(password), source); {
	case errors.Is(err, auth.ErrRateLimited):
		refuse(w, http.StatusTooManyRequests, "too many password attempts; wait for the window to pass")
		return
	case errors.Is(err, auth.ErrUnauthenticated):
		refuse(w, http.StatusForbidden, "the password is not the account's")
		return
	case err != nil:
		h.internal(w, "check the password again", err)
		return
	}
	got, err := h.svc.SetCredential(r.Context(), r.PathValue("id"), revision, c, actorOf(p))
	h.answer(w, "set a package source credential", http.StatusOK, got, err)
}
