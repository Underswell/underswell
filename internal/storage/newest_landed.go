package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// NewestLandedCommit is the final commit of the newest landed result (settled port), or "" when nothing has landed,
// of a task of project only.
func (r *SettledReader) NewestLandedCommit(ctx context.Context, project string) (string, error) {
	var commit string
	err := r.pool.QueryRow(ctx,
		`SELECT l.final_commit FROM settled_landings l JOIN settled_decisions d ON d.id = l.decision_id
		JOIN tasks t ON t.id = d.task_id WHERE l.outcome = 'landed' AND t.project = $1 ORDER BY l.settled_at DESC LIMIT 1`,
		project).Scan(&commit)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read newest landed commit: %w", err)
	}
	return commit, nil
}
