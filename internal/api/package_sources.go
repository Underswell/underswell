package api

import (
	"log/slog"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authweb"
)

// Dynamic sandbox slice 2: the company package sources. Every route is the first account's browser session
// only: authweb refuses every bearer (the agent's included) before the handler, and the handler refuses another
// account. Writes are POST, so authweb's origin, CSRF, JSON and body-limit checks apply. No answer, refusal or
// log line holds a credential value.

// SourcesPath is the routes' root.
const SourcesPath = "/api/package-sources"

// SourceRoutes are the package-source routes, which the server adds to the table.
func SourceRoutes(svc SourceService, reenter Reentry, log *slog.Logger) []authweb.Route {
	return sourceRoutes(&sourcesHandler{handler: &handler{log: log}, svc: svc, reenter: reenter})
}

func sourceRoutes(h *sourcesHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodGet, Path: SourcesPath, Auth: authweb.BrowserSession, Handle: h.owner(h.list)},
		{Method: http.MethodPost, Path: SourcesPath, Auth: authweb.BrowserSession, Handle: h.owner(h.add)},
		{Method: http.MethodPost, Path: SourcesPath + "/{id}", Auth: authweb.BrowserSession, Handle: h.owner(h.set)},
		{Method: http.MethodPost, Path: SourcesPath + "/{id}/remove", Auth: authweb.BrowserSession, Handle: h.owner(h.remove)},
		{Method: http.MethodPost, Path: SourcesPath + "/{id}/credential", Auth: authweb.BrowserSession, Handle: h.owner(h.credential)},
	}
}

// owner refuses every principal but the first account's browser session.
func (h *sourcesHandler) owner(next func(http.ResponseWriter, *http.Request, auth.Principal)) func(http.ResponseWriter, *http.Request, auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p auth.Principal) {
		if p.Via != auth.ViaSession || !p.First || p.AccountID == "" {
			refuse(w, http.StatusForbidden, "only the first account's browser session manages package sources")
			return
		}
		next(w, r, p)
	}
}
