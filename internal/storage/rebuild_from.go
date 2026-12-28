package storage

import (
	"context"
	"fmt"
)

// RebuildsFrom reads the rebuild records whose source is the task (uw_reader), oldest first; none for a task never
// rebuilt. A plan entry's try follows its task to the newest rebuild.
func (r *SettledReader) RebuildsFrom(ctx context.Context, sourceTaskID string) ([]Rebuild, error) {
	rows, err := r.pool.Query(ctx, "SELECT task_id::text, source_task_id::text, source_attempt_id::text, source_final_commit, old_base, new_base, try"+
		" FROM task_rebuilds WHERE source_task_id = $1 ORDER BY created_at, task_id", sourceTaskID)
	if err != nil {
		return nil, fmt.Errorf("read the rebuilds of a task: %w", err)
	}
	defer rows.Close()
	var out []Rebuild
	for rows.Next() {
		var b Rebuild
		if err := rows.Scan(&b.TaskID, &b.SourceTaskID, &b.SourceAttemptID, &b.SourceFinalCommit, &b.OldBase, &b.NewBase, &b.Try); err != nil {
			return nil, fmt.Errorf("read the rebuilds of a task: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the rebuilds of a task: %w", err)
	}
	return out, nil
}
