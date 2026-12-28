package storage

import (
	"context"
	"fmt"
)

// The Planner switch's settled read.

// SwitchFlips reads a project's latest flips, newest first, at most limit (settled port).
func (r *SettledReader) SwitchFlips(ctx context.Context, project string, limit int) ([]StoredSwitchFlip, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, coalesce(prev_id, 0), project, state, account_id::text, reason, flipped_at
		 FROM settled_planner_switch_flips WHERE project = $1 ORDER BY id DESC LIMIT $2`, project, limit)
	if err != nil {
		return nil, fmt.Errorf("read switch flips: %w", err)
	}
	defer rows.Close()
	var out []StoredSwitchFlip
	for rows.Next() {
		var f StoredSwitchFlip
		if err := rows.Scan(&f.ID, &f.PrevID, &f.Project, &f.State, &f.AccountID, &f.Reason, &f.FlippedAt); err != nil {
			return nil, fmt.Errorf("read switch flips: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read switch flips: %w", err)
	}
	return out, nil
}
