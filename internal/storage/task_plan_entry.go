package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrNoPlanEntry is a task that no plan entry created (a console or rebuild task).
var ErrNoPlanEntry = errors.New("the task is no plan entry's task")

// TaskPlanEntry is the plan entry try that created a task (011): its plan, the plan's path in the project, the
// entry's label and the try (console v2 S3c). The entry's lane is in the plan file, not here.
type TaskPlanEntry struct {
	PlanID, PlanPath, Entry string
	Try                     int
}

// TaskPlanEntry reads the plan entry try of a task (settled port; plan rows are immutable), or ErrNoPlanEntry.
func (r *SettledReader) TaskPlanEntry(ctx context.Context, taskID string) (TaskPlanEntry, error) {
	var e TaskPlanEntry
	err := r.pool.QueryRow(ctx, `SELECT e.plan_id::text, p.plan_path, e.entry, e.try FROM plan_entry_tasks e
		JOIN plans p ON p.id = e.plan_id WHERE e.task_id::text = $1`, taskID).Scan(&e.PlanID, &e.PlanPath, &e.Entry, &e.Try)
	if errors.Is(err, pgx.ErrNoRows) {
		return TaskPlanEntry{}, ErrNoPlanEntry
	}
	if err != nil {
		return TaskPlanEntry{}, fmt.Errorf("read the task's plan entry: %w", err)
	}
	return e, nil
}
