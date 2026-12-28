package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/product"
	"underswell/internal/storage"
)

// ErrNotRebuildable is a source task whose candidate cannot be rebuilt: no landing target, a workflow of more than
// one step at a moved target (ErrMultiStepMoved), no passing final attempt, a reject or a landing result, or no
// landing volume left. Nothing is created; the sequencer then gives the entry a new try with the model or stops.
var ErrNotRebuildable = errors.New("the task's candidate cannot be rebuilt")

// ErrMultiStepMoved is an ErrNotRebuildable with its reason: a source whose product has more than one step is
// never replayed, and its target moved from its base. At its base the same source is ErrNotStale, so the
// lander approves and lands a multi-step task at the target's head.
var ErrMultiStepMoved = fmt.Errorf("%w: its workflow has more than one step and the target moved from its base; only a new try at the head lands it", ErrNotRebuildable)

// source is what a rebuild reads of its source task before it takes a slot: the stored task, its product and its
// passing final attempt. 017's trigger checks the binding again in the create. steps is set only for a multi-step
// source: it has no final attempt to replay; rebuildHead answers its freshness.
type source struct {
	task  storage.Task
	prod  product.Product
	final rebuildSource
	steps int
}

func notRebuildable(id, why string, a ...any) error {
	return fmt.Errorf("engine: task %s: %w: %s", id, ErrNotRebuildable, fmt.Sprintf(why, a...))
}

// rebuildProduct is the task's product as a rebuild runs it: the product its input selects, never its dynamic form. A
// rebuild prepares no dependencies, and the dynamic form of an observer runs only on a preparation.
func (e *Engine) rebuildProduct(t Task) (product.Product, error) {
	if base, err := e.products().Select(t.ProductInput); err == nil {
		return base, nil
	}
	return e.productOf(t) // the selection's refusal, as a run gives it
}

// sourceOf reads and checks the source task through the settled reads.
func (e *Engine) sourceOf(ctx context.Context, id string) (source, error) {
	t, err := e.cfg.Rebuilds.Tasks.Task(ctx, id)
	if err != nil {
		return source{}, fmt.Errorf("engine: read the source task %s: %w", id, err)
	}
	if t.Target == (storage.Target{}) {
		return source{}, notRebuildable(id, "it has no landing target")
	}
	p, err := e.rebuildProduct(Task{ID: id, ProductInput: t.ProductInput})
	if err != nil {
		return source{}, err
	}
	if len(p.Workflow) != 1 { // Its freshness first, in rebuildHead; never replayed
		return source{task: t, prod: p, steps: len(p.Workflow)}, nil
	}
	phases, err := e.cfg.VerdictReads.Phases(ctx, id)
	if err != nil {
		return source{}, fmt.Errorf("engine: read the phases of task %s: %w", id, err)
	}
	if len(phases) != 1 || phases[0].Status != "succeeded" || phases[0].Verdict != "pass" || phases[0].FinalCommit == "" {
		return source{}, notRebuildable(id, "its final attempt is not a passing candidate")
	}
	d, err := e.cfg.VerdictReads.TaskDecision(ctx, id)
	switch {
	case errors.Is(err, storage.ErrNoDecision):
	case err != nil:
		return source{}, fmt.Errorf("engine: read the decision of task %s: %w", id, err)
	case d.Action != "approve":
		return source{}, notRebuildable(id, "its candidate was rejected")
	default:
		if _, err := e.cfg.VerdictReads.LandingResult(ctx, d.ID); !errors.Is(err, storage.ErrNoLandingResult) {
			return source{}, notRebuildable(id, "its decision has a landing result, or it cannot be read (%v)", err)
		}
	}
	return source{task: t, prod: p, final: rebuildSource{attempt: phases[0].AttemptID, oldBase: t.BaseCommit, final: phases[0].FinalCommit}}, nil
}
