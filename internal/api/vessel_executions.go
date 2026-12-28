package api

import (
	"net/http"
	"strconv"

	"underswell/internal/auth"
	"underswell/internal/storage"
	"underswell/internal/vessel/wire"
)

// executions lists executions: state open, settled or all (default), runner a runner id, limit 1 to 200
// (default 50); any other parameter or value is 400. No spec, sealed result or artifact leaves here: GET
// /api/vessel/jobs/{id} stays the detail.
func (v *vesselHandler) executions(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	at := v.clock()
	q, args := storage.VesselExecutionQuery{State: "all", Limit: 50}, r.URL.Query()
	for k, vals := range args {
		n, err := strconv.Atoi(vals[0])
		switch {
		case len(vals) != 1, k == "state" && vals[0] != "open" && vals[0] != "settled" && vals[0] != "all",
			k == "runner" && !wire.IsUUID(vals[0]), k == "limit" && (err != nil || n < 1 || n > 200),
			k != "state" && k != "runner" && k != "limit":
			refuse(w, http.StatusBadRequest, "state is open, settled or all; runner a runner id; limit 1 to 200")
			return
		case k == "state":
			q.State = vals[0]
		case k == "runner":
			q.RunnerID = vals[0]
		default:
			q.Limit = n
		}
	}
	list, err := v.admin.Executions(r.Context(), q)
	if err != nil {
		v.internal(w, "vessel executions", err)
		return
	}
	views := []map[string]any{}
	for _, x := range list {
		views = append(views, executionView(x))
	}
	writeJSON(w, http.StatusOK, labelled(map[string]any{"observed_at": at, "executions": views}))
}

// executionView is one row of the list: the job's needs and, once settled, its result row.
func executionView(x storage.VesselExecutionView) map[string]any {
	m := map[string]any{"execution_id": x.ExecutionID, "job_id": x.JobID, "origin_kind": x.OriginKind, "origin_task_id": orNull(x.OriginTaskID),
		"product": x.Product, "created_by": x.CreatedBy, "created_at": x.CreatedAt, "os": x.OS, "arch": x.Arch, "timeout_seconds": x.TimeoutSeconds,
		"runner_id": orNull(x.RunnerID), "runner_name": orNull(x.RunnerName), "assigned_at": x.AssignedAt, "heartbeat_at": x.HeartbeatAt,
		"runner_phase": x.RunnerPhase, "cancel_requested_at": x.CancelRequestedAt, "settled_at": x.SettledAt,
		"state": vesselState(x.SettledAt, x.CancelRequestedAt, x.AssignedAt), "result": nil}
	if res := x.Result; res != nil {
		m["result"] = map[string]any{"source": res.Source, "runner_id": orNull(res.RunnerID), "outcome": res.Outcome, "reason": res.Reason,
			"evidence_complete": res.EvidenceComplete, "artifact_count": res.ArtifactCount, "stored_at": res.StoredAt, "ack_id": res.AckID}
	}
	return m
}
