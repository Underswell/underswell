package server

import (
	"net/http"
	"slices"
	"strings"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/console"
	"underswell/internal/webui"
	"underswell/internal/wizard"
)

// withApp is the console's routes, the console v2 mount at /app/ and the constant GET /wizard/state of a server with a
// project.
func withApp(pages []authweb.Route) []authweb.Route {
	return append(toPlaced(pages), webui.Route(), wizard.RunningState())
}

// toPlaced leads a browser to the placed console.
func toPlaced(pages []authweb.Route) []authweb.Route {
	pages = slices.Clone(pages)
	for i, page := range pages {
		if page.Method != http.MethodGet || page.Path != console.SignInPath {
			continue
		}
		pages[i].Handle = func(w http.ResponseWriter, r *http.Request, p auth.Principal) {
			if webui.Placed() && r.URL.RawQuery == "" && strings.Contains(r.Header.Get("Accept"), "text/html") {
				http.Redirect(w, r, "/app/", http.StatusSeeOther)
				return
			}
			page.Handle(w, r, p)
		}
	}
	return pages
}
