package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/vessel/vesselstate"
	"underswell/internal/vessel/wire"
)

// Cancel is a person's cancel: an unassigned execution is settled withdrawn at once and never assigned later; an
// assigned one gets cancel_requested_at, and its runner ends the job. It answers withdrawn or cancel_requested;
// a settled one is ErrConflict. Asked again it is ErrAlready, with cancel_requested while the runner has not
// ended it.
func (s *VesselStore) Cancel(ctx context.Context, executionID string) (string, error) {
	state, _, err := s.CancelJob(ctx, executionID)
	return state, err
}

// CancelJob is Cancel that also gives the execution's job, read by the query that locks its row, "" when that gave
// no row: the record of who did what names a job by its own id, never by the execution's.
func (s *VesselStore) CancelJob(ctx context.Context, executionID string) (state, job string, err error) {
	state, err = s.settleOrMark(ctx, executionID, wire.Withdrawn, &job, func(tx pgx.Tx, assigned bool) (string, error) {
		if assigned {
			tag, err := tx.Exec(ctx, "UPDATE vessel_executions SET cancel_requested_at = clock_timestamp() WHERE id = $1 AND cancel_requested_at IS NULL", executionID)
			if err == nil && tag.RowsAffected() == 0 {
				err = vesselstate.ErrAlready
			}
			return "cancel_requested", err
		}
		return wire.Withdrawn, serverRow(ctx, tx, executionID, wire.Withdrawn, "")
	})
	return state, job, err
}

// Abandon is a person's abandon (section 2.8): the server settles abandoned_by_administrator with
// the reason. Never automatic.
func (s *VesselStore) Abandon(ctx context.Context, executionID, reason string) error {
	_, err := s.AbandonJob(ctx, executionID, reason)
	return err
}

// AbandonJob is Abandon that also gives the execution's job, as CancelJob does.
func (s *VesselStore) AbandonJob(ctx context.Context, executionID, reason string) (job string, err error) {
	_, err = s.settleOrMark(ctx, executionID, wire.Abandoned, &job, func(tx pgx.Tx, _ bool) (string, error) {
		return wire.Abandoned, serverRow(ctx, tx, executionID, wire.Abandoned, reason)
	})
	return job, err
}

func serverRow(ctx context.Context, tx pgx.Tx, executionID, outcome, reason string) error {
	_, err := tx.Exec(ctx, "INSERT INTO vessel_results (execution_id, source, outcome, reason, evidence_complete, artifact_count, result, result_digest) VALUES ($1, 'server', $2, $3, false, 0, $4, $5)",
		executionID, outcome, reason, []byte{}, wire.Sum(nil))
	return err
}

func (s *VesselStore) settleOrMark(ctx context.Context, executionID, wanted string, job *string, act func(pgx.Tx, bool) (string, error)) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("vessel settle: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var assigned, settled bool
	err = tx.QueryRow(ctx, "SELECT runner_id IS NOT NULL, settled_at IS NOT NULL, job_id::text FROM vessel_executions WHERE id = $1 FOR UPDATE", executionID).Scan(&assigned, &settled, job)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", vesselstate.ErrNotFound
	case err != nil:
		return "", fmt.Errorf("vessel settle: %w", err)
	case settled:
		var asked bool // whether a person settled it so before
		// a read for the line alone
		read, cancel := BeginActWithin(ctx)
		defer cancel()
		err = tx.QueryRow(read, "SELECT EXISTS (SELECT 1 FROM vessel_results WHERE execution_id = $1 AND source = 'server' AND outcome = $2)", executionID, wanted).Scan(&asked)
		switch {
		case err != nil: // settled is known already: a conflict, whatever the record would have said
			return "", fmt.Errorf("vessel settle: %w: %w", vesselstate.ErrConflict, err)
		case asked:
			return "", vesselstate.ErrAlready
		}
		return "", vesselstate.ErrConflict
	}
	state, err := act(tx, assigned)
	if errors.Is(err, vesselstate.ErrAlready) {
		return state, vesselstate.ErrAlready // nothing to commit
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		return "", fmt.Errorf("vessel settle: %w", err)
	}
	return state, nil
}
