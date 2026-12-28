package engine

import (
	"context"
	"time"
)

// Bound returns a context for one attempt that ends before the caller's own deadline (for the
// end-to-end suite, its own timeout), leaving `reserve` for the teardown and the settlement. A
// process killed by its own timeout cannot clean up, so the attempt must end first. The attempt is
// also capped at `limit`. hasDeadline false means the caller has none and only the cap applies. A
// deadline closer than the reserve gives a context that is already over, so no attempt starts.
func Bound(parent context.Context, deadline time.Time, hasDeadline bool, reserve, limit time.Duration) (context.Context, context.CancelFunc) {
	end := time.Now().Add(limit)
	if hasDeadline && deadline.Add(-reserve).Before(end) {
		end = deadline.Add(-reserve)
	}
	return context.WithDeadline(parent, end)
}
