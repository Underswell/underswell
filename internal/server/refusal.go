package server

import (
	"net/http"

	"underswell/internal/authweb"
)

// Refused reports whether code is what a server started with o answers to a request without a credential to the route r
// (a non-public route that is not a console one): 401 or 403 when the server mounts r, 404 when r is a conditional route
// o leaves out. Any other status, 200 included, is not a refusal. The e2e walks of the table judge every route by it.
func Refused(o Options, r authweb.Route, code int) bool {
	if !Mounted(o, r) {
		return code == http.StatusNotFound
	}
	return code == http.StatusUnauthorized || code == http.StatusForbidden
}

// stopAtRedirect makes a client hand back the first response of a request instead of following a redirect.
func stopAtRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// RawClient is the client the e2e walks of the table send their requests with: a route answering with a redirect is judged by that
// redirect (a 302 is not a refusal), not by the status of the page it points to. Every call gives a new client, so a caller that
// changes the redirect policy of the one it got changes nothing for the next.
func RawClient() *http.Client { return &http.Client{CheckRedirect: stopAtRedirect} }
