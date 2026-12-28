package api

import (
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/vessel/vesselstate"
)

func (v *vesselHandler) create(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var j vesselstate.NewJob
	if !v.on(w, r) {
		return
	}
	if err := decode(r, &j); err != nil {
		refuseBody(w, err, "invalid JSON body")
		return
	}
	created, err := v.jobs.Create(r.Context(), j, p.Username)
	if err == nil {
		writeJSON(w, http.StatusCreated, map[string]string{"job_id": created.JobID, "execution_id": created.ExecutionID})
		return
	}
	v.answer(w, "vessel create", err, nil)
}

func (v *vesselHandler) cancel(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if v.on(w, r) {
		state, err := v.jobs.Cancel(r.Context(), r.PathValue("id"))
		v.answer(w, "vessel cancel", err, map[string]string{"execution_id": r.PathValue("id"), "state": state})
	}
}

func (v *vesselHandler) abandon(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	var body struct{ Reason string }
	if !v.on(w, r) {
		return
	}
	if err := decode(r, &body); err != nil || body.Reason == "" || len(body.Reason) > 4096 {
		refuseBody(w, err, "an abandon needs a reason of at most 4096 bytes")
		return
	}
	err := v.jobs.Abandon(r.Context(), r.PathValue("id"), body.Reason)
	v.answer(w, "vessel abandon", err, map[string]string{"execution_id": r.PathValue("id"), "state": "abandoned_by_administrator"})
}
