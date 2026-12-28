package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/vessel/wire"
)

// Instance is the server instance id that migration 015 made once.
func (s *VesselStore) Instance(ctx context.Context) (string, error) {
	var id string
	if err := s.pool.QueryRow(ctx, "SELECT id::text FROM vessel_instance").Scan(&id); err != nil {
		return "", fmt.Errorf("vessel instance: %w", err)
	}
	return id, nil
}

// Report appends a runner's hello as its live capability report.
func (s *VesselStore) Report(ctx context.Context, runnerID string, hello []byte) error {
	if _, err := s.pool.Exec(ctx, "INSERT INTO vessel_runner_reports (runner_id, hello) VALUES ($1, $2)", runnerID, string(hello)); err != nil {
		return fmt.Errorf("vessel report: %w", err)
	}
	return nil
}

// Outstanding is the execution this runner holds unsettled, or nil.
func (s *VesselStore) Outstanding(ctx context.Context, runnerID string) (*wire.Outstanding, error) {
	var o wire.Outstanding
	err := s.pool.QueryRow(ctx, "SELECT id::text, claim_id FROM vessel_executions WHERE runner_id = $1 AND settled_at IS NULL", runnerID).Scan(&o.ExecutionID, &o.ClaimID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("vessel outstanding: %w", err)
	}
	return &o, nil
}
