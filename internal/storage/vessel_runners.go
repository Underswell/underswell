package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"underswell/internal/authstate"
	"underswell/internal/vessel/vesselstate"
)

// UW Vessel C1 V7: runner registrations and their token digests, on uw_auth. A runner is never a
// person; only the digest of a token's secret is stored.

// RegisterRunner stores a runner registration and returns its id.
func (s *AuthStore) RegisterRunner(ctx context.Context, name, registeredBy string) (string, error) {
	var id string
	if err := s.pool.QueryRow(ctx, "INSERT INTO vessel_runners (name, registered_by) VALUES ($1, $2) RETURNING id::text", name, registeredBy).Scan(&id); err != nil {
		return "", fmt.Errorf("register runner: %w", err)
	}
	return id, nil
}

// RegisterRunnerToken stores a token digest for an unretired runner, expiring ttl after now on the
// database clock, and returns that expiry; a ttl outside (0, 7 days] is ErrBearerTTL.
func (s *AuthStore) RegisterRunnerToken(ctx context.Context, id, runnerID string, digest []byte, ttl time.Duration) (time.Time, error) {
	if err := authstate.ValidateBearerTTL(ttl); err != nil {
		return time.Time{}, err
	}
	var expires time.Time
	err := s.pool.QueryRow(ctx, "INSERT INTO vessel_runner_tokens (id, runner_id, secret_digest, expires_at) SELECT $1, id, $3, now() + $4 * interval '1 microsecond' FROM vessel_runners WHERE id = $2 AND retired_at IS NULL RETURNING expires_at",
		id, runnerID, digest, ttl.Microseconds()).Scan(&expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, fmt.Errorf("no unretired runner %s", runnerID)
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("register runner token: %w", err)
	}
	return expires, nil
}

// LiveRunnerToken reads an unrevoked, unexpired token of an unretired runner, or ErrNoToken.
func (s *AuthStore) LiveRunnerToken(ctx context.Context, id string) (vesselstate.Token, error) {
	var t vesselstate.Token
	err := s.pool.QueryRow(ctx, "SELECT t.runner_id::text, t.secret_digest, t.expires_at FROM vessel_runner_tokens t JOIN vessel_runners r ON r.id = t.runner_id WHERE t.id = $1 AND t.revoked_at IS NULL AND t.expires_at > clock_timestamp() AND r.retired_at IS NULL",
		id).Scan(&t.RunnerID, &t.SecretDigest, &t.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return vesselstate.Token{}, vesselstate.ErrNoToken
	}
	if err != nil {
		return vesselstate.Token{}, fmt.Errorf("read runner token: %w", err)
	}
	return t, nil
}
