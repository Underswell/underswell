package api

import (
	"errors"
	"net/http"
	"slices"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// tellModel says how a request on the list ended; the history keeps the model by its name, as a setting.
func tellModel(w http.ResponseWriter, o did.Outcome, name string) {
	tellThing(w, o, did.Thing{Kind: did.SettingThing, Name: name})
}

// refuseModel is a refusal that the page tells apart by its code.
func refuseModel(w http.ResponseWriter, status int, code, reason string) {
	writeJSON(w, status, map[string]string{"error": reason, "code": code})
}

// prove starts the proof that adds a name when it works: 202 when it starts, 200 with the stored proof when this
// same request was made before.
func (h *modelHandler) prove(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	tell(w, did.Refused, "", "")
	var q proveRequest
	if err := decode(r, &q); err != nil {
		refuseBody(w, err, "the body is not a request for a proof")
		return
	}
	rows, err := h.reads.ModelRows(r.Context())
	if err != nil {
		h.internal(w, "read the list of models", err)
		return
	}
	if err := q.check(slices.ContainsFunc(rows, func(m storage.ModelRow) bool { return m.Name == q.Name })); err != nil {
		refuseModel(w, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	// A request made before is answered before anything that may have changed since.
	before, err := h.writes.Proof(r.Context(), q.ID)
	stored := err == nil
	if err != nil && !errors.Is(err, storage.ErrUnknown) {
		h.internal(w, "read the proof", err)
		return
	}
	if stored && (before.Runtime != q.Runtime || before.Name != q.Name || before.Effort != q.Effort || before.AccountID != p.AccountID) {
		refuseModel(w, http.StatusConflict, "conflict", storage.ErrProofConflict.Error())
		return
	}
	if stored {
		tellModel(w, did.Already, q.Name)
		writeJSON(w, http.StatusOK, proofJSON(before))
		return
	}
	if h.Prover == nil {
		refuseModel(w, http.StatusConflict, "no-project", "there is no project yet: no model can be proved")
		return
	}
	if why := h.unconnected(q.Runtime); why != "" {
		refuseModel(w, http.StatusConflict, "no-provider", why)
		return
	}
	if !slices.Contains(h.runtimes, q.Runtime) {
		refuseModel(w, http.StatusConflict, "no-provider", "this provider does not serve here")
		return
	}
	got, err := h.Prover.Start(r.Context(), storage.ModelProof{ID: q.ID, Runtime: q.Runtime, Name: q.Name,
		Effort: q.Effort, AccountID: p.AccountID}, q.Nickname, q.Trains)
	switch {
	case errors.Is(err, storage.ErrProofBusy):
		refuseModel(w, http.StatusConflict, "busy", err.Error())
	case errors.Is(err, storage.ErrProofConflict):
		refuseModel(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, storage.ErrOtherProvider):
		refuseModel(w, http.StatusConflict, "other-provider", err.Error())
	case err != nil:
		h.internal(w, "start the proof", err)
	default:
		tellModel(w, did.Accepted, q.Name)
		writeJSON(w, http.StatusAccepted, proofJSON(got))
	}
}
