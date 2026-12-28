package api

import (
	"log/slog"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authweb"
)

// Dynamic sandbox slice 2 (design addendum 3.4): the image trust settings. Every route is the first account's
// browser session only: authweb refuses every bearer (the agent's included) before the handler, and the handler
// refuses another account. Writes are POST, so authweb's origin, CSRF, JSON and body-limit checks apply, and each
// write takes the account's password again.

// TrustPath is the routes' root.
const TrustPath = "/api/image-trust"

// TrustRoutes are the image trust routes, which the server adds to the table.
func TrustRoutes(svc TrustService, reenter Reentry, log *slog.Logger) []authweb.Route {
	return trustRoutes(&trustHandler{handler: &handler{log: log}, svc: svc, reenter: reenter})
}

func trustRoutes(h *trustHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodGet, Path: TrustPath, Auth: authweb.BrowserSession, Handle: h.owner(h.list)},
		{Method: http.MethodPost, Path: TrustPath, Auth: authweb.BrowserSession, Handle: h.owner(h.set)},
		{Method: http.MethodPost, Path: TrustPath + "/remove", Auth: authweb.BrowserSession, Handle: h.owner(h.remove)},
	}
}

// owner refuses every principal but the first account's browser session.
func (h *trustHandler) owner(next func(http.ResponseWriter, *http.Request, auth.Principal)) func(http.ResponseWriter, *http.Request, auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p auth.Principal) {
		if p.Via != auth.ViaSession || !p.First || p.AccountID == "" {
			refuse(w, http.StatusForbidden, "only the first account's browser session manages image trust")
			return
		}
		next(w, r, p)
	}
}
