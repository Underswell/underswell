package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// A passing, reviewed final candidate gone stale after another lane landed is rebuilt as a new task at the
// target's new head: its commits are replayed in a replay container, with no model, and the rebuilt candidate is
// verified again. Its approval is its own (368, C1): nothing carries over.

// RebuildStore is the rebuild's one create (pkg-lanes-b7): the task, its record and its attempt in one transaction.
type RebuildStore interface {
	CreateRebuildAndOpenAttempt(ctx context.Context, r storage.NewRebuild, engineInstance string) (taskID, attemptID string, err error)
}

// SourceTasks reads the source task as stored (uw_reader).
type SourceTasks interface {
	Task(ctx context.Context, id string) (storage.Task, error)
}

// Replayer replays a source candidate onto a rebuild attempt's worktree in the replay container (pkg-lanes-b14).
type Replayer interface {
	Replay(ctx context.Context, rebuild, source, head, oldBase, final string) (sandbox.ReplayResult, error)
}

// The real ports.
var (
	_ RebuildStore = (*storage.EngineStore)(nil)
	_ SourceTasks  = (*storage.TaskReader)(nil)
	_ Replayer     = (*sandbox.Engine)(nil)
)

// Rebuilds are the engine's rebuild ports, separate from Store and Sandboxes. The zero value refuses every rebuild
// (ErrRebuildNotConfigured); New refuses one that sets some and not all.
type Rebuilds struct {
	Store   RebuildStore
	Tasks   SourceTasks
	Replays Replayer
}

// rebuildSource is a rebuild task's source candidate: the source's final attempt (its landing volume holds the
// candidate), the source's base and the candidate's commit.
type rebuildSource struct{ attempt, oldBase, final string }

// RebuildConflict begins the reason of a rebuild attempt whose replay conflicted; the conflicted paths follow it,
// joined by ", ". The sequencer reads it (one new try with the model).
const RebuildConflict = "rebuild conflict: "

// ErrRebuildNotConfigured: this engine has no rebuild ports or no target reader.
var ErrRebuildNotConfigured = errors.New("rebuild is not configured")

// checkRebuilds refuses rebuild ports that are set in part.
func checkRebuilds(r Rebuilds) error {
	set := 0
	for _, p := range []bool{r.Store != nil, r.Tasks != nil, r.Replays != nil} {
		if p {
			set++
		}
	}
	if set != 0 && set != 3 {
		return fmt.Errorf("engine: Rebuilds sets %d of its 3 ports; want all or none", set)
	}
	return nil
}
