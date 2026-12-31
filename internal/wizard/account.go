package wizard

import (
	"errors"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authstate"
	"underswell/internal/onekey"
)

// FirstUser is the first console account's name wherever Underswell creates it: up's page, the wizard's page and enroll.
const FirstUser = "underswell"

// account creates the first account for the holder of the setup code and signs it in. The order is fixed: body, code form,
// accounts, code, expiry, validators, create, sign in. Nothing of the body is echoed or logged.
func (s *server) account(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if s.state.pageOnly && s.state.CodeStatus() == "none" {
		refuse(w, http.StatusConflict, noInstaller, noInstallerAccount)
		return
	}
	body, ok := readStrings(r, "code", "username", "password")
	if !ok {
		refuse(w, http.StatusBadRequest, "bad_body", "the body must be {code, username, password}")
		return
	}
	code, username, password := body["code"], body["username"], []byte(body["password"])
	if !onekey.ParseCode(code) {
		refuse(w, http.StatusForbidden, "code_refused", "the setup code is not accepted")
		return
	}
	exist, err := s.accounts.AccountsExist(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	switch {
	case exist:
		refuse(w, http.StatusGone, "account_exists", "the first account already exists")
		return
	case !s.state.Matches(code):
		refuse(w, http.StatusForbidden, "code_refused", "the setup code is not accepted")
		return
	case s.state.CodeStatus() != "valid":
		refuse(w, http.StatusGone, "code_expired", "the setup code has expired")
		return
	case auth.ValidateUsername(username) != nil || username != FirstUser:
		refuse(w, http.StatusUnprocessableEntity, "username_refused", "the username is not accepted")
		return
	case auth.ValidatePassword(password) != nil:
		refuse(w, http.StatusUnprocessableEntity, "password_refused", "the password is not accepted")
		return
	}
	_, err = s.accounts.CreateFirstAccountOnPage(r.Context(), username, password)
	if errors.Is(err, authstate.ErrFirstAccountExists) {
		refuse(w, http.StatusGone, "account_exists", "the first account already exists")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	s.signIn(w, r, username, password)
}
