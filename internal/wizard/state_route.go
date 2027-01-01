package wizard

import (
	"net/http"
	"slices"

	"underswell/internal/auth"
	"underswell/internal/authweb"
)

// withKnown adds the providers this server knows, only for a page that asks (?known): a page of the release before
// takes no other key.
func withKnown(r *http.Request, v map[string]any) map[string]any {
	if r.URL.Query().Has("known") {
		v["known"] = append([]string{}, Providers...)
	}
	return v
}

// forPage are the connected providers as the page takes them: one that does not ask which names the server knows is a
// page of the release before, and it refuses a whole answer that holds a name it has not.
func forPage(r *http.Request, providers []string) []string {
	if r.URL.Query().Has("known") {
		return providers
	}
	return slices.DeleteFunc(slices.Clone(providers), func(name string) bool { return name == "copilot" })
}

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
	writeJSON(w, http.StatusOK, withKnown(r, view(s.state.mode(), account, s.state.CodeStatus(), registration, refusal, forPage(r, s.state.providers))))
}

// RunningState is GET /wizard/state of a server with a project: a constant, it counts no account (recorded limit L9).
func RunningState() authweb.Route {
	return authweb.Route{Method: http.MethodGet, Path: "/wizard/state", Auth: authweb.Public,
		Handle: func(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
			writeJSON(w, http.StatusOK, withKnown(r, view("running", "exists", "none", "registered", "", nil)))
		}}
}
