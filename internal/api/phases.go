package api

import (
	"errors"
	"net/http"

	"underswell/internal/auth"
)

// Console v2 slice 1: GET /api/tasks/{id}/phases lists every settled phase of the task. (checked)
func (h *handler) phases(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	t, err := h.taskView(r.Context(), r.PathValue("id"))
	if errors.Is(err, ErrUnknown) {
		refuse(w, http.StatusNotFound, "unknown task")
		return
	}
	if err != nil {
		h.internal(w, "read task", err)
		return
	}
	settled, err := h.settled.Phases(r.Context(), t.ID)
	if err != nil {
		h.internal(w, "read phases", err)
		return
	}
	// first_attempt is true when every listed phase passed, false when one did not, null when none is listed. (checked)
	var firstAttempt any
	if len(settled) > 0 {
		firstAttempt = true
		for _, phase := range settled {
			if phase.Status != "succeeded" || phase.Verdict != "pass" {
				firstAttempt = false
				break
			}
		}
	}
	phases := make([]map[string]any, 0, len(settled))
	for _, p := range settled {
		// Console v2 slice 2: each phase shows the model its settled attempt ran. (checked)
		a, err := h.settled.Attempt(r.Context(), p.AttemptID)
		if err != nil {
			h.internal(w, "read phase attempt", err)
			return
		}
		// Each phase shows the role, the runtime and the revision of its selection.
		recs, err := h.settled.Ledger(r.Context(), p.AttemptID)
		if err != nil {
			h.internal(w, "read phase ledger", err)
			return
		}
		sel := selectionFields(ledgerEvidence(recs))
		// Console v2 slice 2: each phase shows when its settled attempt started and ended. (checked)
		phases = append(phases, map[string]any{"ordinal": p.Ordinal, "attempt_id": p.AttemptID, "status": p.Status,
			"verdict": p.Verdict, "final_commit": p.FinalCommit, "snapshot_digest": p.SnapshotDigest, "model": a.Model,
			"started_at": stamp(a.StartedAt), "ended_at": stamp(a.EndedAt), "role": sel["role"], "runtime": sel["runtime"], "revision": sel["revision"]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"task_id": t.ID, "phases": phases, "first_attempt": firstAttempt})
}
