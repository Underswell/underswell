package sequencer

import (
	"context"
	"io"

	"underswell/internal/engine"
	"underswell/internal/storage"
)

// The sequencer's ports. It writes only its own records; it writes no decision, landing or flip and
// starts no container.

// Store is the sequencer's records as uw_engine. *storage.EngineStore is the real one.
type Store interface {
	RegisterPlan(ctx context.Context, p storage.NewPlan) (string, error)
	EndPlan(ctx context.Context, planID, outcome, reason string) error
	Plans(ctx context.Context) ([]storage.StoredPlan, error)
	EntryTasks(ctx context.Context, planID string) ([]storage.PlanEntryTask, error)
}

// Reads are the settled reads as uw_reader. *storage.SettledReader is the real one.
type Reads interface {
	LandedTasks(ctx context.Context) ([]storage.LandedTask, error)
	TaskInput(ctx context.Context, taskID string) ([]byte, error)
	Decision(ctx context.Context, id string) (storage.StoredDecision, error)
	TaskDecision(ctx context.Context, taskID string) (storage.StoredDecision, error)
	LandingResult(ctx context.Context, decisionID string) (storage.StoredLandingResult, error)
	FinalAttempt(ctx context.Context, taskID string) (storage.SettledAttempt, error)
	Verdict(ctx context.Context, attemptID string) (storage.StoredVerdict, error)
	ReviewArtifact(ctx context.Context, attemptID string) (storage.StoredReviewArtifact, error)
}

// Engine is the engine's Submit. *engine.Engine is the real one.
type Engine interface {
	Submit(ctx, run context.Context, s engine.Submission) (engine.Submitted, error)
}

var (
	_ Store  = (*storage.EngineStore)(nil)
	_ Reads  = (*storage.SettledReader)(nil)
	_ Engine = (*engine.Engine)(nil)
)

// Config is the sequencer's composition; every field is required. Project is the source every
// entry's task gets. PlanOf says which plan a landed task's product input asks to run, if any: the
// composition gives the Planner's own decoder, since the core imports no product.
type Config struct {
	Store   Store
	Reads   Reads
	Engine  Engine
	Project engine.Submission
	PlanOf  func(input []byte) (planID string, ok bool)
	Log     io.Writer
	Slots   int // lanes B (lc24): entries in flight at once across lanes, one per lane; 0 or 1 is A-strict
}
