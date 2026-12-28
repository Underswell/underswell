package api

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/storage"
)

// [auth]: POST /api/tasks/{id}/rebuild asks the engine to rebuild the task's stale candidate at the target's head.
// It has the decide route's authorization: a signed-in console session with its CSRF header, or a bearer allowed
// to decide (authweb.SessionOrBearer). It only creates a task: the rebuilt candidate needs its own decision (368,
// C1); no approval carries over.

// RebuildTask is a rebuild request: the stale task, the account that asks, the try (1, or 2 after an errored first).
type RebuildTask struct {
	TaskID, RequestedBy string
	Try                 int
}

// Rebuilds is the starter's rebuild, a port separate from Starter; the server's starter is the real one.
type Rebuilds interface {
	Rebuild(ctx context.Context, t RebuildTask) (Created, error)
}

// The engine's rebuild refusals, as the starter names them; nothing was created.
var (
	ErrRebuildNotConfigured = errors.New("rebuild is not configured")
	ErrNotRebuildable       = errors.New("the task's candidate cannot be rebuilt")
	ErrNotStale             = errors.New("the target is still at the task's base: nothing to rebuild")
)

// ErrMultiStepMoved is the refusal of a multi-step task whose target moved from its base, with its reason;
// it is an ErrNotRebuildable. At its base such a task is ErrNotStale.
var ErrMultiStepMoved = fmt.Errorf("%w: its workflow has more than one step and the target moved from its base; only a new try at the head lands it", ErrNotRebuildable)

// rebuildRefusal is the fixed text of a refused rebuild.
func rebuildRefusal(err error) string {
	for _, known := range []error{ErrMultiStepMoved, ErrNotRebuildable, ErrNotStale, storage.ErrRebuildTried, storage.ErrRebuildRefused} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "the rebuild is refused"
}
