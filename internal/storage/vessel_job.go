package storage

import (
	"context"
	"fmt"

	"underswell/internal/vessel/vesselstate"
	"underswell/internal/vessel/wire"
)

// CreateJob inserts the job, its inputs and its one execution in one transaction; an unknown
// origin task is vesselstate.ErrNotFound.
func (s *VesselStore) CreateJob(ctx context.Context, j VesselJob) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("vessel job: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, "INSERT INTO vessel_jobs (id, origin_kind, origin_task_id, product, created_by, os, arch, timeout_seconds, spec, spec_digest) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)",
		j.ID, j.OriginKind, orNull(j.OriginTaskID), j.Product, j.CreatedBy, j.OS, j.Arch, j.TimeoutSeconds, j.Spec, wire.Sum(j.Spec)); err != nil {
		if code, _ := pgErrorCode(err); code == "23503" {
			return fmt.Errorf("vessel job: no origin task %s: %w", j.OriginTaskID, vesselstate.ErrNotFound)
		}
		return fmt.Errorf("vessel job: %w", err)
	}
	for _, in := range j.Inputs {
		if _, err := tx.Exec(ctx, "INSERT INTO vessel_inputs (job_id, name, kind, attempt_id, commit_id, content_digest, archive_sha256, bytes) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
			j.ID, in.Name, in.Kind, orNull(in.AttemptID), orNull(in.Commit), in.ContentDigest, in.ArchiveSHA256, in.Bytes); err != nil {
			return fmt.Errorf("vessel input %s: %w", in.Name, err)
		}
	}
	if _, err := tx.Exec(ctx, "INSERT INTO vessel_executions (id, job_id) VALUES ($1, $2)", j.ExecutionID, j.ID); err != nil {
		return fmt.Errorf("vessel execution: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("vessel job: %w", err)
	}
	return nil
}
