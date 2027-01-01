package api

import (
	"context"
	"errors"
	"io"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// The explicit land request, with the route and command of the table ("uw land <decision-id>" is
// POST /api/decisions/{id}/land). The approval is the intent; this request is the separate,
// explicit step. It goes through the same route table and guard as every route (the session with
// POST, Origin and CSRF, or the minted bearer). The engine lands under its existing exclusion; this
// package only asks it, through the narrow port below, and answers with the terminal result read
// back through the settled read port.

var (
	// ErrNotApproved: the decision is a reject; nothing lands and nothing is settled.
	ErrNotApproved = errors.New("the decision is not an approval: nothing lands")
	// ErrLandingUnresolved: the outcome is unknown and nothing was settled; the next explicit request
	// reads the target again.
	ErrLandingUnresolved = errors.New("the landing is unresolved")
	// ErrLandingNotConfigured: this server has no project to land on.
	ErrLandingNotConfigured = errors.New("landing is not configured on this server")
	// ErrLandingBackup: the backup the engine makes before a land writes failed; nothing was written
	// or settled, and the decision can be landed again.
	ErrLandingBackup = errors.New("the landing backup failed")
)

// Landings is the engine's land request: it lands one decision, or says why it settled nothing
// (ErrNotApproved, ErrLandingUnresolved, ErrLandingNotConfigured, ErrLandingBackup, storage.ErrNoDecision,
// storage.ErrAttemptOpen while another workflow holds the engine's one slot). accountID is the
// requester's: the authenticated principal's account id, and nothing else of the principal. again says
// that the result was stored before this request, which wrote nothing.
type Landings interface {
	Land(ctx context.Context, decisionID, accountID string) (again bool, err error)
}

// land serves POST /api/decisions/{id}/land. It takes no body.
func (h *handler) land(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	id := r.PathValue("id")
	tell(w, did.Refused, did.DecisionThing, id)
	if !uuid.MatchString(id) {
		refuse(w, http.StatusNotFound, "unknown decision")
		return
	}
	if body, err := io.ReadAll(r.Body); err != nil || len(body) != 0 {
		refuse(w, http.StatusBadRequest, "a land request takes no body")
		return
	}
	if p.Via != auth.ViaSession && !h.tokenMayLand(w, r, id) {
		return
	}
	again, err := h.landings.Land(r.Context(), id, p.AccountID)
	switch {
	case errors.Is(err, storage.ErrNoDecision):
		refuse(w, http.StatusNotFound, "unknown decision")
		return
	case errors.Is(err, ErrNotApproved):
		conflict(w, "not-approved", ErrNotApproved.Error())
		return
	case errors.Is(err, ErrLandingNotConfigured):
		conflict(w, "landing-not-configured", ErrLandingNotConfigured.Error())
		return
	case errors.Is(err, ErrLandingBackup):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "outcome": "backup-failed", "code": "backup-failed"})
		return
	case errors.Is(err, ErrLandingUnresolved):
		tell(w, did.Unknown, did.DecisionThing, id)
		unresolvedLanding(w)
		return
	case errors.Is(err, ErrLandBusy): // another land holds Land's own exclusion (lanes B); no outcome field
		conflict(w, "land-busy", ErrLandBusy.Error())
		return
	case errors.Is(err, storage.ErrAttemptOpen):
		// Refused before anything is attempted, as create answers it; no outcome field, so it is never
		// read as the unresolved landing above.
		conflict(w, "attempt-open", "an attempt is already open")
		return
	case err != nil:
		tell(w, did.Unknown, did.DecisionThing, id)
		h.internal(w, "land", err)
		return
	}
	tell(w, did.Unknown, did.DecisionThing, id) // until the settled result is read
	res, err := h.settled.LandingResult(r.Context(), id)
	switch {
	case errors.Is(err, storage.ErrNoLandingResult):
		unresolvedLanding(w) // nothing is shown as settled that the settled port cannot read
	case err != nil:
		h.internal(w, "read landing result", err)
	default:
		outcome := did.Done
		switch {
		case res.Outcome == "refused": // asked again too: nothing was ever landed
			outcome = did.Refused
		case again, res.AlreadyThere: // found made: nothing was landed by this request
			outcome = did.Already
		}
		tell(w, outcome, did.DecisionThing, id)
		writeJSON(w, http.StatusOK, landingJSON(res))
	}
}

// tokenMayLand answers, and says no, when there is no decision, when it cannot be read or when it is the
// policy's: such a decision is landed by Bosun's own act, or by a person in a browser session, and by no token.
func (h *handler) tokenMayLand(w http.ResponseWriter, r *http.Request, id string) bool {
	d, err := h.settled.Decision(r.Context(), id)
	switch {
	case errors.Is(err, storage.ErrNoDecision):
		refuse(w, http.StatusNotFound, "unknown decision")
		return false
	case err != nil:
		h.internal(w, "read decision", err)
		return false
	case d.Via == storage.ViaPolicy:
		conflict(w, "policy-decision", "a policy made this decision: no token lands it; a browser session does")
		return false
	}
	return true
}

func unresolvedLanding(w http.ResponseWriter) {
	writeJSON(w, http.StatusConflict, map[string]string{"error": ErrLandingUnresolved.Error(), "outcome": "unresolved", "code": "landing-unresolved"})
}

// landingJSON is a settled landing result: "landed" or "refused".
func landingJSON(r storage.StoredLandingResult) map[string]any {
	return map[string]any{
		"decision_id": r.DecisionID, "outcome": r.Outcome, "final_commit": r.FinalCommit, "expected_old": r.ExpectedOld,
		"observed": r.Observed, "already_there": r.AlreadyThere, "reason": r.Reason, "settled_at": stamp(r.SettledAt),
		"requested_by": orNull(r.RequestedBy), // migration 018: null is "not recorded"
		"requested_as": orNull(r.RequestedAs), // migration 035: "person", "bosun", null is "not recorded"
	}
}
