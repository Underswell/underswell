package api

import (
	"errors"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/vessel/vesselstate"
)

func (v *vesselHandler) create(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var j vesselstate.NewJob
	tell(w, did.Refused, "", "")
	if !v.on(w, r) {
		return
	}
	if err := decode(r, &j); err != nil {
		refuseBody(w, err, "invalid JSON body")
		return
	}
	created, err := v.jobs.Create(r.Context(), j, p.Username)
	if err == nil {
		tell(w, did.Done, did.JobThing, created.JobID)
		writeJSON(w, http.StatusCreated, map[string]string{"job_id": created.JobID, "execution_id": created.ExecutionID})
		return
	}
	if !vesselRefused(err) {
		tell(w, did.Unknown, "", "")
	}
	v.answer(w, "vessel create", err, nil)
}

func (v *vesselHandler) cancel(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	id := r.PathValue("id")
	tell(w, did.Refused, "", "")
	if v.on(w, r) {
		state, job, err := v.jobs.CancelJob(r.Context(), id) // the record names the job, never the execution
		outcome := did.Done
		switch {
		case errors.Is(err, vesselstate.ErrAlready):
			outcome = did.Already
			if state != "" { // asked of its runner before: answered as the first time
				err = nil
			}
		case err != nil:
			outcome = vesselOutcome(err)
		case state == "cancel_requested":
			outcome = did.Accepted
		}
		tell(w, outcome, did.JobThing, job)
		v.answer(w, "vessel cancel", err, map[string]string{"execution_id": r.PathValue("id"), "state": state})
	}
}

func (v *vesselHandler) abandon(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	var body struct{ Reason string }
	id := r.PathValue("id")
	tell(w, did.Refused, "", "")
	if !v.on(w, r) {
		return
	}
	if err := decode(r, &body); err != nil || body.Reason == "" || len(body.Reason) > 4096 {
		refuseBody(w, err, "an abandon needs a reason of at most 4096 bytes")
		return
	}
	job, err := v.jobs.AbandonJob(r.Context(), id, body.Reason) // the record names the job, never the execution
	outcome := did.Done
	switch {
	case errors.Is(err, vesselstate.ErrAlready):
		outcome = did.Already
	case err != nil:
		outcome = vesselOutcome(err)
	}
	tell(w, outcome, did.JobThing, job)
	v.answer(w, "vessel abandon", err, map[string]string{"execution_id": r.PathValue("id"), "state": "abandoned_by_administrator"})
}

// vesselRefused says that the error is one of the store's refusals, all found before anything is written.
func vesselRefused(err error) bool {
	return errors.Is(err, vesselstate.ErrInvalid) || errors.Is(err, vesselstate.ErrNotFound) || errors.Is(err, vesselstate.ErrConflict)
}

// vesselOutcome is the word for a cancel or an abandon that failed.
func vesselOutcome(err error) did.Outcome {
	if vesselRefused(err) {
		return did.Refused
	}
	return did.Unknown
}
