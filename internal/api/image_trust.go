package api

import (
	"log/slog"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/authweb"
)

// Dynamic sandbox slice 2 (design addendum 3.4): the image trust settings. Every route is a signed-in person's browser
// session only: authweb refuses every bearer (the agent's included) before the handler, and the handler refuses a
// principal that is no person. Writes are POST, so authweb's origin, CSRF, JSON and body-limit checks apply, and each
// write takes the account's password again.

// TrustPath is the routes' root.
const TrustPath = "/api/image-trust"

// TrustRoutes are the image trust routes, which the server adds to the table.
func TrustRoutes(svc TrustService, reenter Reentry, log *slog.Logger) []authweb.Route {
	return trustRoutes(&trustHandler{handler: &handler{log: log}, svc: svc, reenter: reenter})
}

const trustRefusal = "only a signed-in person's browser session manages image trust"

func trustRoutes(h *trustHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodGet, Path: TrustPath, Auth: authweb.BrowserSession, Handle: personOnly(trustRefusal, h.list)},
		{Method: http.MethodPost, Path: TrustPath, Auth: authweb.BrowserSession, Act: did.ImageTrustSet, Handle: personOnly(trustRefusal, h.set)},
		{Method: http.MethodPost, Path: TrustPath + "/remove", Auth: authweb.BrowserSession, Act: did.ImageTrustSet, Handle: personOnly(trustRefusal, h.remove)},
	}
}
