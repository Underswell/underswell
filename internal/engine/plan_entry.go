package engine

import (
	"context"
	"errors"

	"underswell/internal/storage"
)

// The Planner sequencer's submission carries its entry try, and its task is stored by the
// sequencer's own create statement, which also records the try and reads the switch. Every other
// check of Submit holds.

// PlanEntries is that statement: storage.ErrEntryExists, storage.ErrAttemptOpen and
// storage.ErrSwitchOff leave nothing written. *storage.EngineStore is the real one.
type PlanEntries interface {
	CreatePlanEntryTask(ctx context.Context, t storage.NewTask, e storage.PlanEntry, engineInstance string) (taskID, attemptID string, err error)
}

var _ PlanEntries = (*storage.EngineStore)(nil)

// ErrNoPlanEntries is a submission with an entry try in an engine without the PlanEntries port.
var ErrNoPlanEntries = errors.New("the plan entry create is not configured")

// storeTask stores the submission's task and opens its attempt on execution slot slot in one statement.
func (e *Engine) storeTask(ctx context.Context, s Submission, slot int) (taskID, attemptID string, err error) {
	nt, err := e.firstTask(s, slot) // the first attempt's key and its slot (lanes B)
	if err != nil {
		return "", "", err
	}
	if s.Entry == nil {
		return e.cfg.Store.CreateTaskAndOpenAttempt(ctx, nt, e.cfg.Instance)
	}
	if e.cfg.Sequencer.PlanEntries == nil {
		return "", "", ErrNoPlanEntries
	}
	return e.cfg.Sequencer.PlanEntries.CreatePlanEntryTask(ctx, nt, *s.Entry, e.cfg.Instance)
}

// Sequencer is the engine's ports to the Planner sequencer.
type Sequencer struct {
	PlanEntries PlanEntries // the create statement; nil refuses an entry try
	Wake        func()      // the sequencer's wake (wake.go); it must not block, nil calls nothing
}
