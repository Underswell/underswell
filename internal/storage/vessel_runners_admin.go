package storage

import (
	"context"
	"fmt"

	"underswell/internal/vessel/vesselstate"
)

// RevokeRunnerToken revokes an unrevoked runner token; false when there is none.
func (s *AuthStore) RevokeRunnerToken(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx, "UPDATE vessel_runner_tokens SET revoked_at = clock_timestamp() WHERE id = $1 AND revoked_at IS NULL", id)
	if err != nil {
		return false, fmt.Errorf("revoke runner token: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// RetireRunner ends a registration and revokes its tokens in one transaction; false when there is
// no unretired runner with that id.
func (s *AuthStore) RetireRunner(ctx context.Context, runnerID string) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("retire runner: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	tag, err := tx.Exec(ctx, "UPDATE vessel_runners SET retired_at = clock_timestamp() WHERE id = $1 AND retired_at IS NULL", runnerID)
	if err == nil && tag.RowsAffected() == 1 {
		_, err = tx.Exec(ctx, "UPDATE vessel_runner_tokens SET revoked_at = clock_timestamp() WHERE runner_id = $1 AND revoked_at IS NULL", runnerID)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		return false, fmt.Errorf("retire runner: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Runners lists every registration with its count of live tokens; no digest leaves.
func (s *AuthStore) Runners(ctx context.Context) ([]vesselstate.Runner, error) {
	rows, err := s.pool.Query(ctx, "SELECT r.id::text, r.name, r.registered_by, r.created_at, r.retired_at IS NOT NULL, "+
		"(SELECT count(*) FROM vessel_runner_tokens t WHERE t.runner_id = r.id AND t.revoked_at IS NULL AND t.expires_at > clock_timestamp()) "+
		"FROM vessel_runners r ORDER BY r.created_at, r.id")
	if err != nil {
		return nil, fmt.Errorf("list runners: %w", err)
	}
	defer rows.Close()
	var out []vesselstate.Runner
	for rows.Next() {
		var r vesselstate.Runner
		if err := rows.Scan(&r.ID, &r.Name, &r.RegisteredBy, &r.CreatedAt, &r.Retired, &r.LiveTokens); err != nil {
			return nil, fmt.Errorf("list runners: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
