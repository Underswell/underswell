package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// RecentTask is one row of the task list.
type RecentTask struct {
	ID        string
	CreatedAt time.Time
}

// RecentTasks returns at most limit tasks of the project, or of every project when it is "", newest first. It reads
// only the tasks table.
func (r *TaskReader) RecentTasks(ctx context.Context, project string, limit int) ([]RecentTask, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, created_at FROM tasks WHERE $1 = '' OR project = $1
		ORDER BY created_at DESC, id LIMIT $2`, project, limit)
	if err != nil {
		return nil, fmt.Errorf("read the recent tasks: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RecentTask])
	if err != nil {
		return nil, fmt.Errorf("read the recent tasks: %w", err)
	}
	return list, nil
}
