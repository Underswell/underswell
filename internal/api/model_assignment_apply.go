package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/models"
	"underswell/internal/storage"
)

// The one store of a revision, shared by the POST route and the console's form, and the two routes.

const assignmentThere = "the model assignment already has these entries"

// AssignmentRefusal is a revision the API refused: the status the POST route answers and its fixed
// text, which may be shown to the person.
type AssignmentRefusal struct {
	Status  int
	Reason  string
	Already bool // these entries are the current ones: nothing was left to do
}

func (e *AssignmentRefusal) Error() string { return e.Reason }

// AuthorizeAssignment is the first check of a store, before any read: nil for a signed-in person's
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
	if status, reason, there := checkAssignment(req, cur, h.keys, h.runtimes); status != 0 {
		return storage.StoredAssignment{}, &AssignmentRefusal{Status: status, Reason: reason, Already: there}
	}
	rev := storage.AssignmentRevision{PrevID: req.PrevID, Entries: req.Entries, AccountID: p.AccountID, Reason: req.Reason}
	switch err := h.writes.Store(ctx, rev, h.keys); {
	case errors.Is(err, storage.ErrAssignmentMoved):
		now, readErr := h.reads.CurrentAssignment(ctx)
		return storage.StoredAssignment{}, &AssignmentRefusal{Status: http.StatusConflict, Reason: "the model assignment moved: read it again",
			Already: readErr == nil && models.Digest(req.Entries) == now.Digest}
	case errors.Is(err, storage.ErrAssignmentRefused):
		return storage.StoredAssignment{}, &AssignmentRefusal{Status: http.StatusUnprocessableEntity, Reason: "the model assignment refused the revision"}
	case err != nil:
		return storage.StoredAssignment{}, err
	}
	return h.reads.CurrentAssignment(ctx)
}

// author is the account that stored revision id, read from the revisions beside the current one, so that the
// current assignment's own query (the drain check's too) stays as it is. "" is none, or not read: the answer then
// says null, never a guess.
func (h *assignmentHandler) author(ctx context.Context, id int64) string {
	revs, ok := h.reads.(revisionReads)
	if !ok || id == 0 {
		return ""
	}
	ctx, cancel := storage.BeginActWithin(ctx) // a read of who did what: it holds no request
	defer cancel()
	by := ""
	if err := revs.AssignmentRevisions(ctx, id+1, 1, func(a storage.StoredAssignment, _ int64, account string) {
		if a.ID == id {
			by = account
		}
	}); err != nil {
		h.log.Warn("read the model assignment's author", "err", err)
		return ""
	}
	return by
}

func assignmentRoutes(h *assignmentHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodPost, Path: AssignmentPath, Auth: authweb.BrowserSession, Act: did.ModelsSet, Handle: h.store},
		{Method: http.MethodGet, Path: AssignmentPath, Auth: authweb.SessionOrAnyBearer, Handle: h.read},
	}
}

func (h *assignmentHandler) read(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	cur, err := h.reads.CurrentAssignment(r.Context())
	if err != nil {
		h.internal(w, "read the model assignment", err)
		return
	}
	body := assignmentJSON(cur, h.author(r.Context(), cur.ID), h.keys, h.runtimes)
	if h.def != nil {
		body["default"] = h.def
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *assignmentHandler) store(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	tell(w, did.Refused, "", "") // until the part that does the work says otherwise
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
		if refusal.Already {
			tell(w, did.Already, "", "")
		}
		refuse(w, refusal.Status, refusal.Reason)
		return
	case err != nil:
		h.internal(w, "store the model assignment", err)
		return
	}
	tell(w, did.Done, "", "")
	writeJSON(w, http.StatusCreated, assignmentJSON(cur, h.author(r.Context(), cur.ID), h.keys, h.runtimes))
}
