package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/vessel/vesselstate"
)

// Heartbeat records the runner's phase on the execution it holds and answers whether a person
// asked for a cancel. A settled execution answers its outcome (abandoned_by_administrator); one
// this runner does not hold is vesselstate.ErrNotFound.
func (s *VesselStore) Heartbeat(ctx context.Context, runnerID, executionID, phase string) (cancel bool, settled string, err error) {
	err = s.pool.QueryRow(ctx, "UPDATE vessel_executions SET heartbeat_at = clock_timestamp(), runner_phase = $3 WHERE id = $1 AND runner_id = $2 AND settled_at IS NULL RETURNING cancel_requested_at IS NOT NULL",
		executionID, runnerID, phase).Scan(&cancel)
	if !errors.Is(err, pgx.ErrNoRows) {
		if err != nil {
			return false, "", fmt.Errorf("vessel heartbeat: %w", err)
		}
		return cancel, "", nil
	}
	err = s.pool.QueryRow(ctx, "SELECT r.outcome FROM vessel_results r JOIN vessel_executions e ON e.id = r.execution_id WHERE e.id = $1 AND e.runner_id = $2",
		executionID, runnerID).Scan(&settled)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", vesselstate.ErrNotFound
	}
	if err != nil {
		return false, "", fmt.Errorf("vessel heartbeat: %w", err)
	}
	return false, settled, nil
}

// Input is one input's bytes, only for the runner that holds the unsettled execution.
func (s *VesselStore) Input(ctx context.Context, runnerID, executionID, name string) ([]byte, error) {
	var b []byte
	err := s.pool.QueryRow(ctx, "SELECT i.bytes FROM vessel_inputs i JOIN vessel_executions e ON e.job_id = i.job_id WHERE e.id = $1 AND e.runner_id = $2 AND e.settled_at IS NULL AND i.name = $3",
		executionID, runnerID, name).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, vesselstate.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("vessel input: %w", err)
	}
	return b, nil
}
