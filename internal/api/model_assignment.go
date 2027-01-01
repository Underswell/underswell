package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"

	"underswell/internal/auth"
	"underswell/internal/models"
	"underswell/internal/storage"
)

// The model assignment. The POST stores a revision, for a signed-in person's browser session only, checked
// before anything is read; the GET reads the current revision and writes nothing.

// AssignmentPath is the model assignment's route.
const AssignmentPath = "/api/model-assignment"

type assignmentReads interface {
	CurrentAssignment(ctx context.Context) (storage.StoredAssignment, error)
}

type assignmentWrites interface {
	Store(ctx context.Context, r storage.AssignmentRevision, keys []models.Key) error
}

// ModelDefault is what a job with no stored entry runs on: the unit's runtime, its --model flag and
// the effort such a run has ("" when it passes none).
type ModelDefault struct {
	Runtime string `json:"runtime"`
	Model   string `json:"model"`
	Effort  string `json:"effort"`
}

type assignmentHandler struct {
	*handler
	reads    assignmentReads
	writes   assignmentWrites
	keys     []models.Key  // the unit's product set's keys
	runtimes []string      // the runtimes an entry may name (A6-D2 (a): the unit's one runtime)
	def      *ModelDefault // nil when the composition names none
}

// AssignmentRequest is a revision to store: the revision it replaces (0 for none), why, and its entries.
type AssignmentRequest struct {
	PrevID  int64
	Reason  string
	Entries []models.Entry
	General string // optional: the model chosen for everything
}

var generalName = regexp.MustCompile(`^[a-z0-9][a-z0-9./-]{0,63}$`) // as the column checks it

// authorize lets only a signed-in person's browser session store a revision.
func authorize(p auth.Principal) (int, string) {
	if !p.Person() {
		return http.StatusForbidden, "only a signed-in person's browser session can store a model assignment"
	}
	return 0, ""
}

// parseRequest takes prev_id, reason and entries, and general when it is said; each entry decodes strictly.
func parseRequest(raw map[string]json.RawMessage) (AssignmentRequest, error) {
	var req AssignmentRequest
	want := 3
	if g := raw["general"]; g != nil {
		want = 4
		if err := json.Unmarshal(g, &req.General); err != nil {
			return req, err
		}
	}
	if len(raw) != want || raw["prev_id"] == nil || raw["reason"] == nil || raw["entries"] == nil {
		return req, errors.New("the request needs prev_id, reason and entries, and may say general")
	}
	if err := json.Unmarshal(raw["prev_id"], &req.PrevID); err != nil {
		return req, err
	}
	if err := json.Unmarshal(raw["reason"], &req.Reason); err != nil {
		return req, err
	}
	d := json.NewDecoder(bytes.NewReader(raw["entries"]))
	d.DisallowUnknownFields()
	return req, d.Decode(&req.Entries)
}

// checkAssignment checks a revision against the current one before the write.
func checkAssignment(req AssignmentRequest, cur storage.StoredAssignment, keys []models.Key, runtimes []string) (status int, reason string, already bool) {
	if len(req.Reason) < 1 || len(req.Reason) > 512 {
		return http.StatusUnprocessableEntity, "reason must be 1 to 512 bytes", false
	}
	if req.General != "" && !generalName.MatchString(req.General) {
		return http.StatusUnprocessableEntity, "general must be a model's name", false
	}
	if err := models.ValidateAssignment(req.Entries, keys, cur.Entries...); err != nil {
		return http.StatusUnprocessableEntity, err.Error(), false
	}
	for _, e := range req.Entries {
		if !slices.Contains(runtimes, e.Runtime) && !slices.Contains(cur.Entries, e) {
			return http.StatusUnprocessableEntity, "runtime " + e.Runtime + " is not a runtime of this release", false
		}
	}
	if req.PrevID != cur.ID {
		return http.StatusConflict, "the model assignment moved: read it again", models.Digest(req.Entries) == cur.Digest
	}
	if models.Digest(req.Entries) == cur.Digest {
		return http.StatusUnprocessableEntity, assignmentThere, true
	}
	return 0, "", false
}

// assignmentJSON is the current revision (null for none), the keys and the runtimes.
func assignmentJSON(cur storage.StoredAssignment, by string, keys []models.Key, runtimes []string) map[string]any {
	var current any
	if cur.ID != 0 {
		entries := make([]map[string]string, 0, len(cur.Entries))
		for _, e := range cur.Entries {
			entries = append(entries, map[string]string{"runtime": e.Runtime, "product": e.Product, "role": e.Role, "model": e.Model, "effort": e.Effort})
		}
		current = map[string]any{"id": cur.ID, "digest": cur.Digest, "reason": cur.Reason, "stored_at": stamp(cur.StoredAt), "entries": entries,
			"by": orNull(by), "via": "session"} // only a browser session stores a revision (migration 012)
	}
	list := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		list = append(list, map[string]string{"product": k.Product, "role": k.Role})
	}
	return map[string]any{"current": current, "keys": list, "runtimes": runtimes}
}
