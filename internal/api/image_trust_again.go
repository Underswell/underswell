package api

import (
	"errors"
	"net"
	"net/http"

	"underswell/internal/auth"
)

// again checks the password typed again, under the sign-in limit (auth.Service.Reenter); true when it is the
// account's. The password is in no answer and no log line.
func (h *trustHandler) again(w http.ResponseWriter, r *http.Request, p auth.Principal, password string) bool {
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		source = r.RemoteAddr
	}
	switch err := h.reenter.Reenter(r.Context(), p, []byte(password), source); {
	case err == nil:
		return true
	case errors.Is(err, auth.ErrRateLimited):
		refuse(w, http.StatusTooManyRequests, "too many password attempts; wait for the window to pass")
	case errors.Is(err, auth.ErrUnauthenticated):
		refuse(w, http.StatusForbidden, "the password is not the account's")
	default:
		h.internal(w, "check the password again", err)
	}
	return false
}
