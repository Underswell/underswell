package api

import (
	"context"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/exclusions"
)

// The project's package exclusions. Both routes are the first account's browser session only (authweb refuses every
// bearer before the handler; the handler refuses another account). A write stores one revision through
// exclusions.Service and storage.ExclusionWriter, naming the account.

// ExclusionsPath is the exclusions' route.
const ExclusionsPath = "/api/settings/exclusions"

// ExclusionsService is exclusions.Service, the one apply the host's uw-auth shares.
type ExclusionsService interface {
	Current(ctx context.Context, project string) (exclusions.Setting, error)
	Add(ctx context.Context, project string, names []string, reason string, by exclusions.Actor) (exclusions.Setting, error)
	Remove(ctx context.Context, project string, names []string, reason string, by exclusions.Actor) (exclusions.Setting, error)
	Clear(ctx context.Context, project, reason string, by exclusions.Actor) (exclusions.Setting, error)
}

type exclusionsHandler struct {
	*handler
	svc ExclusionsService
}

func exclusionsRoutes(h *exclusionsHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodGet, Path: ExclusionsPath, Auth: authweb.BrowserSession, Handle: h.owner(h.read)},
		{Method: http.MethodPost, Path: ExclusionsPath, Auth: authweb.BrowserSession, Handle: h.owner(h.change)},
	}
}

// owner refuses every principal but the first account's browser session, before anything is read.
func (h *exclusionsHandler) owner(next func(http.ResponseWriter, *http.Request, auth.Principal)) func(http.ResponseWriter, *http.Request, auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p auth.Principal) {
		if p.Via != auth.ViaSession || !p.First || p.AccountID == "" {
			refuse(w, http.StatusForbidden, "only the first account's browser session manages the project exclusions")
			return
		}
		next(w, r, p)
	}
}

// exclusionsJSON is a project's exclusions as the routes show them; revision is null when none is stored.
func exclusionsJSON(s exclusions.Setting) map[string]any {
	var revision, storedAt any
	if s.ID != 0 {
		revision, storedAt = s.ID, stamp(s.StoredAt)
	}
	return map[string]any{"project": s.Project, "packages": s.Packages, "revision": revision, "reason": s.Reason, "stored_at": storedAt, "changed": s.Changed}
}

func (h *exclusionsHandler) read(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	got, err := h.svc.Current(r.Context(), h.project.Name)
	if err != nil {
		h.internal(w, "read the project exclusions", err)
		return
	}
	writeJSON(w, http.StatusOK, exclusionsJSON(got))
}
