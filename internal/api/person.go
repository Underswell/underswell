package api

import (
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/did"
)

// personOnly is the one door of the settings' handlers: it refuses every principal but a signed-in person's browser
// session, before anything is read. The routes' decision and the database's triggers are the walls before and after it.
func personOnly(refusal string, next func(http.ResponseWriter, *http.Request, auth.Principal)) func(http.ResponseWriter, *http.Request, auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p auth.Principal) {
		tell(w, did.Refused, "", "") // until the part that does the work says otherwise
		if !p.Person() {
			refuse(w, http.StatusForbidden, refusal)
			return
		}
		next(w, r, p)
	}
}
