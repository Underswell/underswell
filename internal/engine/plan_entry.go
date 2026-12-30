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
	if s.Entry == nil && s.Work == nil {
		return e.cfg.Store.CreateTaskAndOpenAttempt(ctx, nt, e.cfg.Instance)
	}
	if s.Work != nil {
		return e.storeWorkTask(ctx, s, nt)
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

// BosunWork names the work item of Bosun's list that a submission is the first task of, and the newest hold and
// practice that the caller saw.
type BosunWork struct {
	At   storage.BosunPlace
	Item int64
	Seen storage.BosunSeen
	// Retry: the one more try, not the first task. The engine sets it.
	Retry bool
}

// WorkItems is the statement that stores such a task and ties it to the item: storage.ErrBosunHeld and the other
// refusals of a work item leave nothing written. BosunTied reads the item's tie under the same lock.
// *storage.EngineStore is the real one.
type WorkItems interface {
	CreateBosunTaskSeen(ctx context.Context, at storage.BosunPlace, item int64, t storage.NewTask, engineInstance string, seen storage.BosunSeen) (taskID, attemptID string, err error)
	BosunTied(ctx context.Context, at storage.BosunPlace, item int64, kind string) (taskID, attemptID string, tied bool, err error)
}

var _ WorkItems = (*storage.EngineStore)(nil)

// ErrNoWorkItems is a submission with a work item in an engine whose store has no such statement;
// ErrTwoCreates is one that also carries a plan entry.
var (
	ErrNoWorkItems = errors.New("the work item create is not configured")
	ErrTwoCreates  = errors.New("a submission is a plan entry or a work item, not both")
)
