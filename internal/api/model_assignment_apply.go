package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/storage"
)

// The one store of a revision, shared by the POST route and the console's form, and the two routes.

// AssignmentRefusal is a revision the API refused: the status the POST route answers and its fixed
// text, which may be shown to the person.
type AssignmentRefusal struct {
	Status int
	Reason string
}

func (e *AssignmentRefusal) Error() string { return e.Reason }

// AuthorizeAssignment is the first check of a store, before any read: nil for the first account's
// browser session, else its *AssignmentRefusal (403).
func AuthorizeAssignment(p auth.Principal) error {
	if status, reason := authorize(p); status != 0 {
		return &AssignmentRefusal{Status: status, Reason: reason}
	}
	return nil
}

// apply authorizes p before any read, reads the current revision, checks the request, stores it
// through the one write port and reads the current revision again. A refusal is an
// *AssignmentRefusal; any other error is a port failure whose text must not be shown.
func (h *assignmentHandler) apply(ctx context.Context, req AssignmentRequest, p auth.Principal) (storage.StoredAssignment, error) {
	if err := AuthorizeAssignment(p); err != nil {
		return storage.StoredAssignment{}, err
	}
	cur, err := h.reads.CurrentAssignment(ctx)
	if err != nil {
		return storage.StoredAssignment{}, err
	}
	if status, reason := checkAssignment(req, cur, h.keys, h.runtimes); status != 0 {
		return storage.StoredAssignment{}, &AssignmentRefusal{Status: status, Reason: reason}
	}
	rev := storage.AssignmentRevision{PrevID: req.PrevID, Entries: req.Entries, AccountID: p.AccountID, Reason: req.Reason}
	switch err := h.writes.Store(ctx, rev, h.keys); {
	case errors.Is(err, storage.ErrAssignmentMoved):
		return storage.StoredAssignment{}, &AssignmentRefusal{Status: http.StatusConflict, Reason: "the model assignment moved: read it again"}
	case errors.Is(err, storage.ErrAssignmentRefused):
		return storage.StoredAssignment{}, &AssignmentRefusal{Status: http.StatusUnprocessableEntity, Reason: "the model assignment refused the revision"}
	case err != nil:
		return storage.StoredAssignment{}, err
	}
	return h.reads.CurrentAssignment(ctx)
}

func assignmentRoutes(h *assignmentHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodPost, Path: AssignmentPath, Auth: authweb.BrowserSession, Handle: h.store},
		{Method: http.MethodGet, Path: AssignmentPath, Auth: authweb.SessionOrAnyBearer, Handle: h.read},
	}
}

func (h *assignmentHandler) read(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	cur, err := h.reads.CurrentAssignment(r.Context())
	if err != nil {
		h.internal(w, "read the model assignment", err)
		return
	}
	body := assignmentJSON(cur, h.keys, h.runtimes)
	if h.def != nil {
		body["default"] = h.def
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *assignmentHandler) store(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var raw map[string]json.RawMessage
	if err := decode(r, &raw); err != nil {
		refuse(w, http.StatusBadRequest, "the body is not a model assignment request")
		return
	}
	req, err := parseRequest(raw)
	if err != nil {
		refuse(w, http.StatusBadRequest, "the body is not a model assignment request")
		return
	}
	cur, err := h.apply(r.Context(), req, p)
	var refusal *AssignmentRefusal
	switch {
	case errors.As(err, &refusal):
		refuse(w, refusal.Status, refusal.Reason)
		return
	case err != nil:
		h.internal(w, "store the model assignment", err)
		return
	}
	writeJSON(w, http.StatusCreated, assignmentJSON(cur, h.keys, h.runtimes))
}
