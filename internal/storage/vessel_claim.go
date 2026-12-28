package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/vessel/vesselstate"
	"underswell/internal/vessel/wire"
)

const claimHeld = "SELECT e.id::text, e.claim_id, j.spec FROM vessel_executions e JOIN vessel_jobs j ON j.id = e.job_id WHERE e.runner_id = $1 AND e.settled_at IS NULL"

// The oldest unassigned, unsettled, uncancelled execution for the OS and arch of the runner's last
// report, within its timeout, taken with SKIP LOCKED; the index allows one unsettled per runner.
const claimNew = "UPDATE vessel_executions x SET runner_id = $1, claim_id = $2, assigned_at = clock_timestamp() FROM vessel_jobs j " +
	"WHERE j.id = x.job_id AND x.id = (SELECT e.id FROM vessel_executions e JOIN vessel_jobs k ON k.id = e.job_id, " +
	"(SELECT hello FROM vessel_runner_reports WHERE runner_id = $1 ORDER BY reported_at DESC LIMIT 1) r " +
	"WHERE e.runner_id IS NULL AND e.settled_at IS NULL AND e.cancel_requested_at IS NULL AND k.os = r.hello->>'OS' AND k.arch = r.hello->>'Arch' " +
	"AND k.timeout_seconds <= $3 ORDER BY e.created_at LIMIT 1 FOR UPDATE OF e SKIP LOCKED) RETURNING x.id::text, x.claim_id, j.spec"

// Claim is one claim statement pair: the runner's held execution first, else a new assignment.
// It reports false when there is nothing; the caller repeats it until its wait ends.
func (s *VesselStore) Claim(ctx context.Context, runnerID, claimID string, maxTimeout int) (wire.Execution, bool, error) {
	var id, claim string
	var spec []byte
	err := s.pool.QueryRow(ctx, claimHeld, runnerID).Scan(&id, &claim, &spec)
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.pool.QueryRow(ctx, claimNew, runnerID, claimID, maxTimeout).Scan(&id, &claim, &spec)
		if code, _ := pgErrorCode(err); code == "23505" || errors.Is(err, pgx.ErrNoRows) {
			return wire.Execution{}, false, nil
		}
	}
	if err != nil {
		return wire.Execution{}, false, fmt.Errorf("vessel claim: %w", err)
	}
	var x wire.Execution
	if err := wire.Decode(spec, &x); err != nil || x.ExecutionID != id {
		return wire.Execution{}, false, fmt.Errorf("vessel claim: stored spec of %s: %w", id, errors.Join(err, vesselstate.ErrInvalid))
	}
	x.ClaimID = claim
	return x, true, nil
}
