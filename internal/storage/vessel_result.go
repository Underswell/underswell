package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/vessel/vesselstate"
	"underswell/internal/vessel/wire"
)

// Deliver is the result transaction. It locks the execution; a stored runner result with the same
// digest answers its ack and inserts nothing; any other stored result is vesselstate.ErrConflict; a
// result or artifacts that do not match the execution are vesselstate.ErrInvalid; else the
// artifacts and then the result row are inserted and the settle trigger closes the execution. The
// caller passes a context detached from the request.
func (s *VesselStore) Deliver(ctx context.Context, runnerID, executionID string, d wire.Delivery) (wire.Ack, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wire.Ack{}, fmt.Errorf("vessel deliver: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var claim *string
	var spec []byte
	err = tx.QueryRow(ctx, "SELECT e.claim_id, j.spec FROM vessel_executions e JOIN vessel_jobs j ON j.id = e.job_id WHERE e.id = $1 AND e.runner_id = $2 FOR UPDATE OF e",
		executionID, runnerID).Scan(&claim, &spec)
	if errors.Is(err, pgx.ErrNoRows) {
		return wire.Ack{}, vesselstate.ErrNotFound
	}
	if err != nil {
		return wire.Ack{}, fmt.Errorf("vessel deliver: %w", err)
	}
	digest := wire.Sum(d.Result)
	if ack, found, err := storedAck(ctx, tx, executionID, digest); found || err != nil {
		return ack, err
	}
	x, r, err := checkDelivery(spec, claim, d)
	if err != nil {
		return wire.Ack{}, fmt.Errorf("vessel deliver %s: %w", executionID, err)
	}
	for _, a := range d.Artifacts {
		if _, err := tx.Exec(ctx, "INSERT INTO vessel_artifacts (execution_id, path, sha256, size, bytes) VALUES ($1, $2, $3, $4, $5)",
			executionID, a.Path, wire.Sum(a.Bytes), len(a.Bytes), a.Bytes); err != nil {
			return wire.Ack{}, fmt.Errorf("vessel artifact %s: %w", a.Path, err)
		}
	}
	ack := wire.Ack{ResultDigest: digest}
	err = tx.QueryRow(ctx, "INSERT INTO vessel_results (execution_id, source, runner_id, outcome, reason, evidence_complete, artifact_count, result, result_digest) VALUES ($1, 'runner', $2, $3, $4, $5, $6, $7, $8) RETURNING ack_id::text, stored_at",
		executionID, runnerID, r.Outcome, r.Reason, r.EvidenceComplete(x), len(d.Artifacts), d.Result, digest).Scan(&ack.AckID, &ack.StoredAt)
	if err != nil {
		return wire.Ack{}, fmt.Errorf("vessel result: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return wire.Ack{}, fmt.Errorf("vessel result: %w", err)
	}
	return ack, nil
}
