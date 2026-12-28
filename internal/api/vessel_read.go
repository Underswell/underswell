package api

import (
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/vessel/wire"
)

// labelled adds the two statements every read of remote evidence carries.
func labelled(m map[string]any) map[string]any {
	m["remote_evidence_label"], m["side_effects_statement"] = wire.RemoteEvidenceLabel, wire.SideEffectsStatement
	return m
}

func (v *vesselHandler) job(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	id := r.PathValue("id")
	if !wire.IsUUID(id) {
		refuse(w, http.StatusNotFound, "not found")
		return
	}
	j, ok, err := v.reads.Job(r.Context(), id)
	switch {
	case err != nil:
		v.internal(w, "vessel job", err)
	case !ok:
		refuse(w, http.StatusNotFound, "not found")
	default:
		writeJSON(w, http.StatusOK, labelled(v.view(j)))
	}
}

func (v *vesselHandler) taskJobs(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	id := r.PathValue("id")
	if !wire.IsUUID(id) {
		refuse(w, http.StatusNotFound, "not found")
		return
	}
	jobs, err := v.reads.TaskJobs(r.Context(), id)
	if err != nil {
		v.internal(w, "vessel task jobs", err)
		return
	}
	views := []map[string]any{}
	for _, j := range jobs {
		views = append(views, v.view(j))
	}
	writeJSON(w, http.StatusOK, labelled(map[string]any{"task_id": id, "jobs": views}))
}
