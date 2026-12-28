package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// listLandings looks, at start, at the landing volumes that targeted tasks left ("pending
// candidates listed at start"). It runs under the engine lock after the 63c recovery, so an attempt
// whose verdict that recovery wrote is decided on it. Each volume that resolves to exactly one
// attempt goes through decideLanding; one that resolves to no single attempt is reported and left
// alone (unknown volumes are reported, never deleted). A failure to list refuses the engine, like
// the other recoveries.
func (e *Engine) listLandings(ctx context.Context) error {
	volumes, err := e.cfg.Sandboxes.LandingVolumes(ctx)
	var unresolved *sandbox.UnresolvedLandingsError
	switch {
	case errors.As(err, &unresolved):
		for _, name := range unresolved.Names {
			e.logf("landing (actor: engine): volume %s resolves to no single attempt; it is left alone", name)
		}
	case err != nil:
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(volumes)) {
		e.decideLanding(ctx, id, volumes[id])
	}
	return nil
}

// decideLanding applies the disposal rule to the landing volume of one attempt, after its verdict
// in the run and at start: the volume is destroyed through the one cleanup tool only when the
// database records, at this moment, that the attempt can never be approved: (2a) its settled status
// is not succeeded, (2b) its verdict is not pass, or (2c) its verdict is pass and its review is
// incomplete. Each of those records is immutable once written, so separate reads decide it without
// a lock or a multi-statement transaction. A missing record or a read error keeps the volume and
// reports it. A failed destruction is reported, never touches the attempt's result, and is retried
// by the next start.
func (e *Engine) decideLanding(ctx context.Context, id, volume string) {
	destroy, why, err := e.landingFate(ctx, id)
	switch {
	case errors.Is(err, storage.ErrNotSettled):
		e.logf("landing (actor: engine): volume %s is not of a settled attempt of this database; it is left alone", volume)
	case err != nil:
		e.logf("landing (actor: engine): volume %s of attempt %s is kept: a read failed: %v", volume, id, err)
	case !destroy:
		e.logf("landing (actor: engine): volume %s of attempt %s is kept: %s", volume, id, why)
	default:
		e.destroyLanding(ctx, id, volume, why)
	}
}

// landingFate reads, in the order, whether the attempt can never be approved (destroy, with which
// case applied) or why its volume is kept. One rule comes first: the volume is this engine's only
// when the attempt's row exists, its stored task has a landing target and the attempt is the task's
// final phase; otherwise it is unknown and kept.
func (e *Engine) landingFate(ctx context.Context, id string) (bool, string, error) {
	a, err := e.cfg.VerdictReads.Attempt(ctx, id)
	if err != nil {
		return false, "", err
	}
	targeted, err := e.cfg.VerdictReads.TaskLanding(ctx, a.TaskID)
	if err != nil {
		return false, "", fmt.Errorf("the task: %w", err)
	}
	if !targeted {
		return false, "unknown: its task has no landing target", nil
	}
	p, err := e.storedProduct(ctx, a.TaskID)
	if err != nil {
		return false, "", err
	}
	if steps := len(p.Workflow); a.Ordinal != steps {
		return false, fmt.Sprintf("unknown: it is phase %d of %d, not its task's final phase", a.Ordinal, steps), nil
	}
	if a.Status != "succeeded" {
		return true, "2a: the settled status is " + a.Status, nil
	}
	v, err := e.cfg.VerdictReads.Verdict(ctx, id)
	switch {
	case errors.Is(err, storage.ErrNoVerdict):
		return false, "pending: it has no verdict yet", nil
	case err != nil:
		return false, "", fmt.Errorf("the verdict: %w", err)
	case v.Outcome != "pass":
		return true, "2b: the verdict is " + v.Outcome, nil
	}
	r, err := e.cfg.VerdictReads.ReviewArtifact(ctx, id)
	switch {
	case errors.Is(err, storage.ErrNoReviewArtifact):
		return false, "pending: its review is not collected yet", nil
	case err != nil:
		return false, "", fmt.Errorf("the review: %w", err)
	case !r.Complete:
		return true, "2c: the review is incomplete: " + r.Reason, nil
	}
	return e.decidedFate(ctx, a, "retained: its candidate is approvable (task "+a.TaskID+")")
}

// decidedFate is the end of landingFate for an approvable candidate (pass, complete review): what
// the task's decision makes of its volume. With no decision, or an approval with no landing result
// yet, the volume is kept (retained is the old answer for no decision); a rejection, or an approval
// whose decision has a terminal result, destroys it, when the decision names this attempt: the
// volume of any other attempt is kept. A failed read keeps it and is reported by decideLanding.
func (e *Engine) decidedFate(ctx context.Context, a storage.SettledAttempt, retained string) (bool, string, error) {
	d, err := e.cfg.VerdictReads.TaskDecision(ctx, a.TaskID)
	switch {
	case errors.Is(err, storage.ErrNoDecision):
		return false, retained, nil
	case err != nil:
		return false, "", fmt.Errorf("the decision: %w", err)
	case d.AttemptID != a.ID:
		return false, "retained: the decision of its task names attempt " + d.AttemptID + ", not this one", nil
	case d.Action == "reject":
		return true, "the decision is a rejection", nil
	case d.Action != "approve":
		return false, "retained: its decision is neither a rejection nor an approval: " + d.Action, nil
	}
	r, err := e.cfg.VerdictReads.LandingResult(ctx, d.ID)
	switch {
	case errors.Is(err, storage.ErrNoLandingResult):
		return false, "retained: its decision is an approval with no landing result yet (task " + a.TaskID + ")", nil
	case err != nil:
		return false, "", fmt.Errorf("the landing result: %w", err)
	}
	return true, landingResultWhy(r.LandingResult), nil
}
