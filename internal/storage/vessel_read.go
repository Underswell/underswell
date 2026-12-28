package storage

import (
	"context"
	"fmt"
)

const vesselJobs = "SELECT job_id::text, execution_id::text, origin_kind, coalesce(origin_task_id::text, ''), product, created_by, coalesce(runner_id::text, ''), " +
	"runner_phase, spec, created_at, assigned_at, heartbeat_at, cancel_requested_at, settled_at FROM vessel_job_progress "

// Job reads one job; ok is false when there is none.
func (r *VesselReader) Job(ctx context.Context, jobID string) (VesselJobView, bool, error) {
	jobs, err := r.jobs(ctx, vesselJobs+"WHERE job_id = $1", jobID)
	if err != nil || len(jobs) == 0 {
		return VesselJobView{}, false, err
	}
	return jobs[0], true, nil
}

// TaskJobs reads the jobs whose origin is the task, oldest first.
func (r *VesselReader) TaskJobs(ctx context.Context, taskID string) ([]VesselJobView, error) {
	return r.jobs(ctx, vesselJobs+"WHERE origin_task_id = $1 ORDER BY created_at, job_id", taskID)
}

func (r *VesselReader) jobs(ctx context.Context, q, id string) ([]VesselJobView, error) {
	rows, err := r.d.pool.Query(ctx, q, id)
	if err != nil {
		return nil, fmt.Errorf("vessel jobs: %w", err)
	}
	defer rows.Close()
	var out []VesselJobView
	for rows.Next() {
		var v VesselJobView
		if err := rows.Scan(&v.JobID, &v.ExecutionID, &v.OriginKind, &v.OriginTaskID, &v.Product, &v.CreatedBy, &v.RunnerID,
			&v.RunnerPhase, &v.Spec, &v.CreatedAt, &v.AssignedAt, &v.HeartbeatAt, &v.CancelRequestedAt, &v.SettledAt); err != nil {
			return nil, fmt.Errorf("vessel jobs: %w", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("vessel jobs: %w", err)
	}
	for i := range out {
		if out[i].SettledAt != nil {
			if err := r.settled(ctx, &out[i]); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}
