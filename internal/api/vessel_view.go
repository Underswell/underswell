package api

import (
	"encoding/json"
	"time"

	"underswell/internal/storage"
)

// view is one job as the API answers it; result and interpretation are null until it is settled.
func (v *vesselHandler) view(j storage.VesselJobView) map[string]any {
	m := map[string]any{"job_id": j.JobID, "execution_id": j.ExecutionID, "origin_kind": j.OriginKind, "origin_task_id": j.OriginTaskID,
		"product": j.Product, "created_by": j.CreatedBy, "created_at": j.CreatedAt, "runner_id": j.RunnerID, "runner_phase": j.RunnerPhase,
		"assigned_at": j.AssignedAt, "heartbeat_at": j.HeartbeatAt, "cancel_requested_at": j.CancelRequestedAt, "settled_at": j.SettledAt,
		"state": vesselState(j.SettledAt, j.CancelRequestedAt, j.AssignedAt), "spec": rawOrNil(j.Spec), "result": nil, "artifacts": []map[string]any{}, "interpretation": nil}
	if res := j.Result; res != nil {
		m["result"] = map[string]any{"source": res.Source, "runner_id": res.RunnerID, "outcome": res.Outcome, "reason": res.Reason,
			"evidence_complete": res.EvidenceComplete, "artifact_count": res.ArtifactCount, "result_digest": res.ResultDigest,
			"ack_id": res.AckID, "stored_at": res.StoredAt, "sealed": rawOrNil(res.Result)}
		if v.jobs != nil {
			m["interpretation"] = v.jobs.Interpret(j)
		}
	}
	for _, a := range j.Artifacts {
		m["artifacts"] = append(m["artifacts"].([]map[string]any), map[string]any{"path": a.Path, "sha256": a.SHA256, "size": a.Size})
	}
	return m
}

// vesselState is a job's or an execution's state, first match: settled, cancel_requested, assigned, queued.
func vesselState(settled, cancelRequested, assigned *time.Time) string {
	switch {
	case settled != nil:
		return "settled"
	case cancelRequested != nil:
		return "cancel_requested"
	case assigned != nil:
		return "assigned"
	}
	return "queued"
}

func rawOrNil(b []byte) any {
	if !json.Valid(b) {
		return nil
	}
	return json.RawMessage(b)
}
