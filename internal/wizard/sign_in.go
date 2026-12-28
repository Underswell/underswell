package wizard

import (
	"net"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authweb"
)

// signIn opens the new account's session. The account exists whatever happens here, so every failure is created_sign_in.
func (s *server) signIn(w http.ResponseWriter, r *http.Request, username string, password []byte) {
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	var started auth.Started
	if err == nil {
		started, err = s.accounts.Start(r.Context(), username, password, "", source)
	}
	if err != nil || started.Challenge != "" || started.Token == "" {
		if err != nil {
			s.log.Warn("wizard: the account was created and not signed in", "error", err.Error())
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "created", "next": "sign_in"})
		return
	}
	http.SetCookie(w, authweb.SessionCookie(r, started.Token))
	writeJSON(w, http.StatusOK, map[string]string{"username": started.Username, "csrf": started.CSRF})
}

func (s *server) internal(w http.ResponseWriter, err error) {
	s.log.Error("wizard internal error", "error", err.Error())
	refuse(w, http.StatusInternalServerError, "internal", "internal error")
}
