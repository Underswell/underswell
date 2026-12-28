package engine

import (
	"context"
	"errors"
	"maps"
	"slices"

	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// The review diff of a targeted task's final candidate.
//
// T2: the review is collected from the landing volume after the copy and before the teardown, held
// in the engine's memory only, and written once through the one write port right after the
// settlement. A start collects, after the 63c recovery and before the landing volumes are decided,
// each final candidate whose review a crash left uncollected. F1: only the collector command's own
// outcome is final; anything else writes nothing, keeps the candidate pending (never destroyable)
// and is collected again at the next start. The diff bytes reach no log.

// collectReview collects the final candidate's review when its landing volume was populated.
func (e *Engine) collectReview(ctx context.Context, a *attempt) {
	if !a.landed {
		return
	}
	res, err := e.cfg.Sandboxes.CollectReview(ctx, sandbox.ReviewRequest{Instance: e.cfg.Instance, Attempt: a.id, Base: a.task.base, Final: a.finalCommit})
	if err != nil {
		e.notCollected(a.id, err)
		return
	}
	a.review = &res
}

// writeReview writes the review collected in the run, after the settlement.
func (e *Engine) writeReview(ctx context.Context, a *attempt) {
	if a.review == nil || e.faultDropReviewWrite(a) { // the e2e build's item 13 hook only
		return
	}
	wctx, cancel := detached(ctx)
	defer cancel()
	e.write(wctx, a.id, a.task.ID, a.task.base, a.finalCommit, *a.review)
}

// write stores one final outcome through the one write port: an artifact that exists is already
// collected; a failed write is reported and the attempt stays pending.
func (e *Engine) write(ctx context.Context, attempt, task, base, final string, res sandbox.ReviewResult) {
	art := storage.ReviewArtifact{AttemptID: attempt, TaskID: task, BaseCommit: base, FinalCommit: final, Complete: res.Complete, Reason: res.Reason}
	if res.Complete {
		art.Diff, art.DiffDigest = res.Diff, storage.DiffDigest(res.Diff)
	}
	err := e.cfg.Reviews.Write(ctx, art)
	switch {
	case errors.Is(err, storage.ErrReviewArtifactExists):
		e.logf("%sattempt %s: already collected; the stored review is kept", reviewActor, attempt)
	case err != nil:
		e.logf("%sattempt %s: the review could not be written: %v; it stays pending and is collected again at the next start", reviewActor, attempt, err)
	case res.Complete:
		e.logf("%sattempt %s: the review is collected (%d bytes, %s, in %s)", reviewActor, attempt, len(res.Diff), art.DiffDigest, res.Elapsed)
	default:
		e.logf("%sattempt %s: the review is incomplete: %s", reviewActor, attempt, res.Reason)
	}
}

const reviewActor = "review (actor: engine): "

func (e *Engine) notCollected(attempt string, err error) {
	e.logf("%sattempt %s: the review was not collected: %v; it stays pending and is collected again at the next start", reviewActor, attempt, err)
}

// recoverReviews removes this instance's leftover review containers (item 8); the others are
// reported by the sandbox's log and left alone.
func (e *Engine) recoverReviews(ctx context.Context) error {
	_, err := e.cfg.Sandboxes.RecoverReviews(ctx, e.cfg.Instance)
	return err
}

// collectPendingReviews is T2's start-up collection: for each landing volume, only when the records
// say its attempt is settled and succeeded, the final phase of a task with a landing target (021
// 2A), with no review artifact and a pass or absent verdict. Anything missing, false or unreadable
// collects nothing. A failure is reported and does not stop the start; nothing is retried within
// it. A listing failure is left to listLandings, which refuses the start.
func (e *Engine) collectPendingReviews(ctx context.Context) {
	volumes, _ := e.cfg.Sandboxes.LandingVolumes(ctx)
	for _, id := range slices.Sorted(maps.Keys(volumes)) {
		task, final, base, ok := e.reviewPending(ctx, id)
		if !ok {
			continue
		}
		res, err := e.cfg.Sandboxes.CollectReview(ctx, sandbox.ReviewRequest{Instance: e.cfg.Instance, Attempt: id, Base: base, Final: final})
		if err != nil {
			e.notCollected(id, err)
			continue
		}
		e.write(ctx, id, task, base, final, res)
	}
}

// reviewPending reads, from the records only, whether item 1 lets a start collect the attempt's
// review, and with which task, final commit and recorded base. A condition that is false is
// reported by the landing volume's decision that follows; an unreadable record is reported here.
func (e *Engine) reviewPending(ctx context.Context, id string) (task, final, base string, ok bool) {
	unreadable := func(what string, err error) (string, string, string, bool) {
		e.logf("%sattempt %s: its %s could not be read: %v; its review is not collected at this start", reviewActor, id, what, err)
		return "", "", "", false
	}
	a, err := e.cfg.VerdictReads.Attempt(ctx, id)
	if err != nil {
		return unreadable("attempt", err)
	}
	if a.Status != "succeeded" || a.FinalCommit == "" {
		return "", "", "", false
	}
	p, err := e.storedProduct(ctx, a.TaskID)
	if err != nil {
		return unreadable("product", err)
	}
	if a.Ordinal != len(p.Workflow) {
		return "", "", "", false
	}
	targeted, err := e.cfg.VerdictReads.TaskLanding(ctx, a.TaskID)
	if err != nil {
		return unreadable("task", err)
	}
	if !targeted {
		return "", "", "", false
	}
	if _, err := e.cfg.VerdictReads.ReviewArtifact(ctx, id); !errors.Is(err, storage.ErrNoReviewArtifact) {
		if err != nil {
			return unreadable("review", err)
		}
		return "", "", "", false
	}
	v, err := e.cfg.VerdictReads.Verdict(ctx, id)
	switch {
	case errors.Is(err, storage.ErrNoVerdict):
	case err != nil:
		return unreadable("verdict", err)
	case v.Outcome != "pass":
		return "", "", "", false
	}
	if base, err = e.cfg.VerdictReads.TaskBase(ctx, a.TaskID); err != nil {
		return unreadable("base", err)
	}
	return a.TaskID, a.FinalCommit, base, true
}
