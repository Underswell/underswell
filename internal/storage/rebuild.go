package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// A passing, completely reviewed final candidate gone stale after another lane landed is rebuilt as a NEW task of
// the same product at the new head, linked to it by one immutable task_rebuilds row (017). The rebuilt candidate
// needs its own decision (368, C1).

// NewRebuild is a rebuild: Task is the rebuild task (the source's project, instruction, target and product input at
// the new base, which is Task.BaseCommit); the source's final attempt, its commit and base; the try, 1 or 2.
type NewRebuild struct {
	Task                                                      NewTask
	SourceTaskID, SourceAttemptID, SourceFinalCommit, OldBase string
	Try                                                       int
}

// Rebuild is a stored rebuild record.
type Rebuild struct {
	TaskID, SourceTaskID, SourceAttemptID, SourceFinalCommit, OldBase, NewBase string
	Try                                                                        int
}

// ErrRebuildRefused: 017's trigger found that the record does not bind (UW010); nothing was stored.
var ErrRebuildRefused = errors.New("the rebuild does not bind to a passing, reviewed final candidate of its source")

// ErrRebuildTried: this try of the source at this base exists; nothing was stored.
var ErrRebuildTried = errors.New("this try of the rebuild exists")

// RebuildModel is the model a rebuild attempt settles with: no model ran (dry run R12).
const RebuildModel = "none:rebuild"

// ErrNoRebuild: the task is not a rebuild.
var ErrNoRebuild = errors.New("the task is not a rebuild")

// rebuildError tells the record's refusals apart.
func rebuildError(err error) error {
	code, constraint := pgErrorCode(err)
	switch {
	case code == "UW010", code == "23514" && strings.HasPrefix(constraint, "task_rebuilds_"): // the base did not move; a third try
		return fmt.Errorf("%w: %v", ErrRebuildRefused, pgMessage(err))
	case code == "23505" && constraint == "task_rebuilds_one_per_try":
		return ErrRebuildTried
	}
	return fmt.Errorf("record the rebuild: %w", err)
}

// RebuildOf reads a task's rebuild record (uw_reader), ErrNoRebuild for a task that is not one.
func (r *SettledReader) RebuildOf(ctx context.Context, taskID string) (Rebuild, error) {
	b := Rebuild{TaskID: taskID}
	err := r.pool.QueryRow(ctx,
		"SELECT source_task_id::text, source_attempt_id::text, source_final_commit, old_base, new_base, try FROM task_rebuilds WHERE task_id = $1",
		taskID).Scan(&b.SourceTaskID, &b.SourceAttemptID, &b.SourceFinalCommit, &b.OldBase, &b.NewBase, &b.Try)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rebuild{}, ErrNoRebuild
	}
	if err != nil {
		return Rebuild{}, fmt.Errorf("read the rebuild record: %w", err)
	}
	return b, nil
}
