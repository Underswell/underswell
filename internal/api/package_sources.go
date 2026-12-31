package api

import (
	"log/slog"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/authweb"
)

// Dynamic sandbox slice 2: the company package sources. Every route is a signed-in person's browser session only:
// authweb refuses every bearer (the agent's included) before the handler, and the handler refuses a principal that is
// no person. Writes are POST, so authweb's origin, CSRF, JSON and body-limit checks apply. No answer, refusal or log
// line holds a credential value.

// SourcesPath is the routes' root.
const SourcesPath = "/api/package-sources"

// SourceRoutes are the package-source routes, which the server adds to the table.
func SourceRoutes(svc SourceService, reenter Reentry, log *slog.Logger) []authweb.Route {
	return sourceRoutes(&sourcesHandler{handler: &handler{log: log}, svc: svc, reenter: reenter})
}

const sourcesRefusal = "only a signed-in person's browser session manages package sources"

func sourceRoutes(h *sourcesHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodGet, Path: SourcesPath, Auth: authweb.BrowserSession, Handle: personOnly(sourcesRefusal, h.list)},
		{Method: http.MethodPost, Path: SourcesPath, Auth: authweb.BrowserSession, Act: did.SourceAdded, Handle: personOnly(sourcesRefusal, h.add)},
		{Method: http.MethodPost, Path: SourcesPath + "/{id}", Auth: authweb.BrowserSession, Act: did.SourceChanged, Handle: personOnly(sourcesRefusal, h.set)},
		{Method: http.MethodPost, Path: SourcesPath + "/{id}/remove", Auth: authweb.BrowserSession, Act: did.SourceRemoved, Handle: personOnly(sourcesRefusal, h.remove)},
		{Method: http.MethodPost, Path: SourcesPath + "/{id}/credential", Auth: authweb.BrowserSession, Act: did.SourceSecretSet, Handle: personOnly(sourcesRefusal, h.credential)},
	}
}
