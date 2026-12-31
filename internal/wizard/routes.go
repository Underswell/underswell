package wizard

import (
	"log/slog"
	"net/http"

	"underswell/internal/authweb"
	"underswell/internal/did"
)

// Routes are the wizard mode's routes (widened in wizard mode only). None answers 401 itself.
func Routes(accounts Accounts, state *State, log *slog.Logger) []authweb.Route {
	s := &server{accounts: accounts, state: state, log: log}
	return []authweb.Route{
		{Method: http.MethodGet, Path: "/wizard/state", Auth: authweb.Public, Handle: s.stateRoute},
		{Method: http.MethodPost, Path: "/wizard/account", Auth: authweb.Public, ByWork: true, Handle: s.account, BodyLimit: accountBodyLimit},
		{Method: http.MethodPost, Path: "/wizard/registration", Auth: authweb.BrowserSession, Act: did.ProjectRegistered, Handle: s.register, BodyLimit: registrationBodyLimit},
		{Method: http.MethodGet, Path: "/wizard/registration", Auth: authweb.Public, Handle: s.registration},
	}
}
