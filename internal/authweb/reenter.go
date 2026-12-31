package authweb

import (
	"context"
	"errors"
	"net"
	"net/http"

	"underswell/internal/auth"
)

// reentered asks the signed-in person her password again, and answers the refusal itself. A wrong one is not the end
// of her session: 403, never 401.
func (h *handler) reentered(w http.ResponseWriter, r *http.Request, p auth.Principal, password string) bool {
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		refuse(w, http.StatusBadRequest, "unknown source")
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), mailWait)
	defer cancel()
	switch err := h.svc.Reenter(ctx, p, []byte(password), source); {
	case errors.Is(err, auth.ErrUnauthenticated):
		refuse(w, http.StatusForbidden, wrongPassword)
	case err != nil:
		h.failed(w, r, err)
	default:
		return true
	}
	return false
}

const wrongPassword = "your current password is not right"
