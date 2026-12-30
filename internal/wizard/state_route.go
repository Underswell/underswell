package wizard

import (
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authweb"
)

// view is the answer of GET /wizard/state; refusal "" is null.
func view(mode, account, code, registration, refusal string, providers []string) map[string]any {
	v := map[string]any{"mode": mode, "account": account, "code": code, "registration": registration, "refusal": nil,
		"providers": append([]string{}, providers...)}
	if refusal != "" {
		v["refusal"] = refusal
	}
	return v
}

func (s *server) stateRoute(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	exist, err := s.accounts.AccountsExist(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	account := "none"
	if exist {
		account = "exists"
	}
	registration, refusal := s.state.Registration()
	writeJSON(w, http.StatusOK, view(s.state.mode(), account, s.state.CodeStatus(), registration, refusal, s.state.providers))
}

// RunningState is GET /wizard/state of a server with a project: a constant, it counts no account (recorded limit L9).
func RunningState() authweb.Route {
	return authweb.Route{Method: http.MethodGet, Path: "/wizard/state", Auth: authweb.Public,
		Handle: func(w http.ResponseWriter, _ *http.Request, _ auth.Principal) {
			writeJSON(w, http.StatusOK, view("running", "exists", "none", "registered", "", nil))
		}}
}
