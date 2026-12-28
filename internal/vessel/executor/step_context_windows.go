package executor

import (
	"context"
	"time"
)

// stepContext is done with Canceled when cancel closes or DeadlineExceeded at deadline.
// The returned func releases it and must be called.
func stepContext(cancel <-chan struct{}, deadline time.Time) (context.Context, context.CancelFunc) {
	base, expire := context.WithDeadline(context.Background(), deadline)
	ctx, abort := context.WithCancel(base)
	select {
	case <-cancel:
		abort()
	default:
		go func() {
			select {
			case <-cancel:
				abort()
			case <-ctx.Done():
			}
		}()
	}
	return ctx, func() { abort(); expire() }
}
