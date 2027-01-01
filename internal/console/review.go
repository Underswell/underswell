package console

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"unicode/utf8"

	"underswell/internal/api"
	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// The review page shows the API's one review projection (the same read as GET
// /api/tasks/{id}/candidate) and writes nothing. Only an approvable candidate gets the approve and
// reject forms; each carries the projection's complete binding back unchanged. The decision form is
// a session POST under the guard's Origin and CSRF checks, decided through the API's one decision
// path as the signed-in account, never an account the form names.

// bindingFields are the decision form's required fields besides the action, one per binding field.
var bindingFields = []string{"attempt_id", "final_commit", "verdict_revision", "evidence_digest", "snapshot_digest",
	"target_repository", "target_ref", "expected_old", "review_digest"}

// reviewData is what the review page shows.
type reviewData struct {
	page
	Candidate api.CandidateView
	Next      string
	Decisions string    // the path the forms post to
	Land      *landData // the Land button of an approved decision; nil otherwise
}

// A1a S5: the review page lists every settled phase of its task. (checked)
func (h *handler) reviewPage(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	v, err := h.runs.Candidate(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, api.ErrUnknown):
		h.render(w, http.StatusNotFound, "run-unknown", "Unknown task.")
		return
	case err != nil:
		h.internal(w, "read candidate", err)
		return
	}
	data := reviewData{page: newPage(p), Candidate: v, Decisions: "/console/tasks/" + v.TaskID + "/decisions"}
	// CN1 (ROADMAP A2, #197): the review page names the next action the person may take. (checked)
	switch v.State {
	case api.StateRunning:
		data.Next = "Next: wait. The workflow is still running; this page shows the verdict once the final attempt is settled and judged."
	case api.StateJudging:
		data.Next = "Next: wait. The final attempt is settled and the verifier is judging it."
	case api.StateNoCandidate:
		data.Next = "Next: wait. No attempt of this task is settled yet."
	case api.StateNoTarget:
		data.Next = "Next: nothing to decide. This task has no landing target."
	case api.StateNotApprovable:
		data.Next = "Next: this candidate cannot be approved. Read why above, then write a corrected task as a new task."
	case api.StateApprovable:
		data.Next = "Next: read the diff and the evidence below, then approve or reject this exact candidate."
		if v.RebuiltAs != "" {
			data.Next = "Next: nothing here. This candidate was rebuilt at the head as task " + v.RebuiltAs + "; review and decide that task."
		}
	case api.StateDecided:
		if d := v.Decision; d != nil {
			switch d.Action {
			case "reject":
				data.Next = "Next: nothing. The candidate was rejected; a correction is a new task."
			case "approve":
				if v.Landing != nil && v.Landing.Outcome == "landed" {
					data.Next = "Next: nothing. The approved candidate has landed."
				} else {
					data.Next = "Next: press Land to incorporate the approved candidate. A refused Land shows its reason, and Land stays offered."
				}
			}
		}
	}
	// Recorded limit 37: the review page shows its decision's landing. (checked)
	if d := v.Decision; d != nil && d.Action == "approve" && (v.Landing == nil || v.Landing.Outcome != "landed") {
		vals, _ := json.Marshal(map[string]string{"action": "land", "decision_id": d.ID})
		data.Land = &landData{Path: data.Decisions, Vals: string(vals)}
	}
	h.render(w, http.StatusOK, "review-page", data)
}

// landData is the Land button: the review page's decision path and its static hx-vals JSON.
type landData struct{ Path, Vals string }

func (h *handler) decide(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	task := uuidOnly(r.PathValue("id"))
	say(w, did.Refused, did.TaskThing, task)
	f, ok := h.formWith(w, r, []string{"action"}, append([]string{"reason", "decision_id"}, bindingFields...)...)
	if !ok {
		return
	}
	if f["action"] == "land" {
		h.land(w, r, p, f)
		return
	}
	if _, extra := f["decision_id"]; extra || !hasAll(f, bindingFields) {
		h.message(w, http.StatusBadRequest, "The form is not the one this page sends.")
		return
	}
	revision, err := strconv.Atoi(f["verdict_revision"])
	if err != nil {
		h.message(w, http.StatusBadRequest, "The form is not the one this page sends.")
		return
	}
	id := r.PathValue("id")
	var precise []did.Act // the route's act says only that a decision was sent: this says which
	switch f["action"] {
	case "approve":
		precise = []did.Act{did.Approved}
	case "reject":
		precise = []did.Act{did.Rejected}
	}
	say(w, did.Refused, did.TaskThing, task, precise...)
	decision, err := h.runs.Decide(r.Context(), p.AccountID, id, api.DecisionRequest{Version: api.DecisionRequestVersion, Action: f["action"], Reason: f["reason"],
		Binding: api.Binding{AttemptID: f["attempt_id"], FinalCommit: f["final_commit"], VerdictRevision: revision, EvidenceDigest: f["evidence_digest"],
			SnapshotDigest: f["snapshot_digest"], TargetRepository: f["target_repository"], TargetRef: f["target_ref"],
			ExpectedOld: f["expected_old"], ReviewDigest: f["review_digest"]}})
	var invalid *api.InvalidDecision
	var conflict *api.DecisionConflict
	var refused *api.DecisionRefused
	var rebuilt *api.DecisionRebuilt
	switch {
	case errors.As(err, &invalid):
		h.message(w, http.StatusBadRequest, invalid.Reason)
	case errors.As(err, &rebuilt):
		h.message(w, http.StatusConflict, fmt.Sprintf("This task was rebuilt as task %s: decide on the rebuild task.", rebuilt.RebuiltAs))
	case errors.Is(err, api.ErrUnknown):
		h.message(w, http.StatusNotFound, "Unknown task.")
	case errors.As(err, &conflict):
		if conflict.Original.Action == f["action"] { // it was so before; who did it first stays the author
			say(w, did.Already, did.DecisionThing, conflict.Original.ID, precise...)
		}
		h.message(w, http.StatusConflict, fmt.Sprintf("The task already has a decision: %s (%s).", api.Outcome(conflict.Original.Action), conflict.Original.ID))
	case errors.As(err, &refused):
		h.message(w, http.StatusUnprocessableEntity, refused.Reason)
	case err != nil:
		say(w, did.Unknown, did.TaskThing, task, precise...)
		h.internal(w, "decide", err)
	default:
		say(w, did.Done, did.DecisionThing, decision, precise...)
		w.Header().Set("HX-Redirect", "/console/tasks/"+id+"/review")
		w.WriteHeader(http.StatusNoContent)
	}
}

func hasAll(f map[string]string, names []string) bool {
	for _, n := range names {
		if _, ok := f[n]; !ok {
			return false
		}
	}
	return true
}

// land lands the page's decision through the API's one land path, as the signed-in account (b2).
func (h *handler) land(w http.ResponseWriter, r *http.Request, p auth.Principal, f map[string]string) {
	decision := uuidOnly(f["decision_id"])
	say(w, did.Refused, did.DecisionThing, decision, did.Landed)
	if len(f) != 2 || f["decision_id"] == "" {
		h.message(w, http.StatusBadRequest, "The form is not the one this page sends.")
		return
	}
	v, err := h.runs.Land(r.Context(), p.AccountID, f["decision_id"])
	switch { // what is not listed here as a refusal before any attempt is said by internal: not known
	case errors.Is(err, api.ErrLandingUnresolved):
		say(w, did.Unknown, did.DecisionThing, decision, did.Landed)
	case err == nil && (v.Again || v.AlreadyThere) && v.Outcome != "refused":
		say(w, did.Already, did.DecisionThing, decision, did.Landed)
	case err == nil && v.Outcome != "refused":
		say(w, did.Done, did.DecisionThing, decision, did.Landed)
	}
	switch {
	case errors.Is(err, api.ErrUnknown):
		h.message(w, http.StatusNotFound, "Unknown decision.")
	case errors.Is(err, api.ErrLandingBackup):
		// Recorded limit 64: the fixed text only; the backup directory's host path goes to the log.
		h.log.Error("console land", "error", err.Error())
		h.message(w, http.StatusConflict, api.ErrLandingBackup.Error())
	case errors.Is(err, api.ErrNotApproved), errors.Is(err, api.ErrLandingNotConfigured), errors.Is(err, api.ErrLandingUnresolved):
		h.message(w, http.StatusConflict, err.Error())
	case errors.Is(err, api.ErrLandBusy):
		h.message(w, http.StatusConflict, "A land is in progress.")
	case errors.Is(err, storage.ErrAttemptOpen):
		h.message(w, http.StatusConflict, "An attempt is already open.")
	case err != nil:
		h.internal(w, "land", err)
	case v.Outcome == "landed":
		h.message(w, http.StatusOK, fmt.Sprintf("Landed: %s (already there: %t).", v.FinalCommit, v.AlreadyThere))
	default:
		h.message(w, http.StatusOK, fmt.Sprintf("Refused: %s (observed %s).", v.Reason, v.Observed))
	}
}

// isText says whether the review diff is shown as text: it is UTF-8. Otherwise the page shows its
// base64, as the JSON projection's diff_base64.
func isText(diff []byte) bool { return utf8.Valid(diff) }

func base64Of(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// decisionFormData is one decision form of the review page. Vals is the action and the complete
// binding as htmx's static hx-vals JSON (no "js:", so htmx evaluates nothing): the form fields
// besides the reason. Every hidden field stays off the page.
type decisionFormData struct {
	Path, Action, Label, Vals string
}

func formOf(path, action, label string, b *api.Binding) (decisionFormData, error) {
	vals, err := json.Marshal(map[string]string{"action": action, "attempt_id": b.AttemptID, "final_commit": b.FinalCommit,
		"verdict_revision": strconv.Itoa(b.VerdictRevision), "evidence_digest": b.EvidenceDigest, "snapshot_digest": b.SnapshotDigest,
		"target_repository": b.TargetRepository, "target_ref": b.TargetRef, "expected_old": b.ExpectedOld, "review_digest": b.ReviewDigest})
	return decisionFormData{Path: path, Action: action, Label: label, Vals: string(vals)}, err
}
