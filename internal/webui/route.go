package webui

import (
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authweb"
)

// Route is the console v2 mount: GET /app/, a PublicAsset mount whose requests ServeApp answers on
// the path the client sent.
func Route() authweb.Route {
	return authweb.Route{Method: http.MethodGet, Path: "/app/", Auth: authweb.PublicAsset, Mount: true,
		Handle: func(w http.ResponseWriter, r *http.Request, _ auth.Principal) { ServeApp(w, r) }}
}
