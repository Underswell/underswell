package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/pkgsource"
)

// The check of a package source: a signed-in person's browser session starts a probe of one source's index through
// the deps proxy with its credential. The checker reads the credential, never this route. The answer holds the id,
// name and revision, whether the index was reached, whether the credential was accepted, a failure class and the
// HTTP status: no value, no text of the source or the proxy. The route changes nothing in the store and takes no
// password again.

// SourceChecker is pkgsource.Checker.
type SourceChecker interface {
	Check(ctx context.Context, id string) (pkgsource.Check, error)
}

type checkHandler struct {
	*sourcesHandler
	checker SourceChecker
}

// SourceCheckRoutes is the check route; the server adds it once it has a probe runner.
func SourceCheckRoutes(c SourceChecker, log *slog.Logger) []authweb.Route {
	h := &checkHandler{sourcesHandler: &sourcesHandler{handler: &handler{log: log}}, checker: c}
	return []authweb.Route{{Method: http.MethodPost, Path: SourcesPath + "/{id}/check", Auth: authweb.BrowserSession, Act: did.SourceChecked, Handle: personOnly(sourcesRefusal, h.check)}}
}

func (h *checkHandler) check(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	var empty map[string]json.RawMessage
	if err := decode(r, &empty); err != nil || empty == nil || len(empty) != 0 || !uuid.MatchString(r.PathValue("id")) {
		refuse(w, http.StatusBadRequest, "the body is an empty object, and the path names a source by its id")
		return
	}
	got, err := h.checker.Check(r.Context(), r.PathValue("id"))
	if err != nil {
		h.refused(w, r.PathValue("id"), err)
		return
	}
	tellThing(w, did.Done, did.Thing{Kind: did.SourceThing, ID: got.ID, Name: got.Name})
	h.log.Info("package source checked", "source", got.ID, "reachable", got.Reachable, "auth", got.Auth, "class", got.Class)
	writeJSON(w, http.StatusOK, map[string]any{"id": got.ID, "name": got.Name, "revision": got.Revision, "reachable": got.Reachable,
		"auth": got.Auth, "class": got.Class, "status": got.Status, "checked_at": got.At})
}
