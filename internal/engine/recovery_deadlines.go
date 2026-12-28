package engine

import (
	"context"
	"time"
)

// A restart after a crash with two live attempts finds two orphans and up to two settled attempts with no verdict.
// Each gets its own deadline, so the first one's slow clean-up or verifier cannot spend the second one's time. The
// start then takes at most one VerifyTimeout per unjudged attempt.

// orphanCleanupBound is one orphan's clean-up and settlement bound, the 2 minutes of detached.
var orphanCleanupBound = 2 * time.Minute

// recoverOneWithin is recoverOne with the orphan's own bound, detached from the start's.
func (e *Engine) recoverOneWithin(ctx context.Context, o OpenAttempt) error {
	octx, cancel := context.WithTimeout(context.WithoutCancel(ctx), orphanCleanupBound)
	defer cancel()
	return e.recoverOne(octx, o)
}

// reverifyWithin re-verifies one settled attempt and destroys its snapshot within its own VerifyTimeout.
func (e *Engine) reverifyWithin(ctx context.Context, id string) error {
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), e.recoveryVerifyTimeout())
	defer cancel()
	v, err := e.reverify(actx, id)
	if err != nil {
		return err
	}
	e.logf("recover (actor: engine): verified settled attempt %s: %s", id, v.Outcome)
	return e.cfg.Sandboxes.DestroySnapshot(actx, id)
}
