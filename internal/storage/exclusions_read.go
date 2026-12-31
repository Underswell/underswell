package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// StoredExclusions is a project's current exclusions: the revision's id (0 is none stored), its names, reason and
// server time. It is a Go value only, never marshalled.
type StoredExclusions struct {
	ID       int64
	Packages []string
	Reason   string
	StoredAt time.Time
	// Who stored the revision and by which way; a way of "" is a revision of before migration 035.
	AccountID, Via string
}

// CurrentExclusions reads project_exclusions_current (migration 022) as uw_reader; none stored is ID 0, no error.
func (r *SettledReader) CurrentExclusions(ctx context.Context, project string) (StoredExclusions, error) {
	var s StoredExclusions
	err := r.pool.QueryRow(ctx, "SELECT id, packages, reason, stored_at, account_id::text, coalesce(via, '') FROM project_exclusions_current WHERE project = $1", project).
		Scan(&s.ID, &s.Packages, &s.Reason, &s.StoredAt, &s.AccountID, &s.Via)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoredExclusions{}, nil
	}
	if err != nil {
		return StoredExclusions{}, fmt.Errorf("read the exclusions of %s: %w", project, err)
	}
	return s, nil
}

// Excluded is the engine's port (engine.Excluder): the names a project's owner excluded, none when none are stored.
func (r *SettledReader) Excluded(ctx context.Context, project string) ([]string, error) {
	s, err := r.CurrentExclusions(ctx, project)
	return s.Packages, err
}

// TaskProject is a stored task's project name, or ErrTaskNotFound: the engine's ProjectOf for a task the API continues.
func (r *SettledReader) TaskProject(ctx context.Context, taskID string) (string, error) {
	var project string
	err := r.pool.QueryRow(ctx, "SELECT project FROM tasks WHERE id::text = $1", taskID).Scan(&project)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrTaskNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read the task's project: %w", err)
	}
	return project, nil
}
