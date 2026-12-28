package runner

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"underswell/internal/vessel/record"
)

// awaitingFlag marks awaiting_credential for status: the server answered 401.
const awaitingFlag = "awaiting_credential"

// retry repeats fn, with the same ids, while its error is retryable: progressive backoff up to the
// configured cap; contact is marked lost from the first failure and cleared on success. A 401 is
// retried too when awaiting is set (delivery: no step runs while awaiting a credential).
func (r *Runner) retry(ctx context.Context, awaiting bool, fn func(context.Context) error) error {
	wait := time.Second
	lost := false
	for {
		err := fn(ctx)
		if err == nil {
			os.Remove(filepath.Join(r.Cfg.StateDir(), awaitingFlag))
			if lost {
				record.SetContactLost(r.Cfg.StateDir(), time.Time{})
				r.logf("contact restored")
			}
			return nil
		}
		if !Retryable(err) && !(awaiting && err == ErrUnauthorized) {
			return err
		}
		if err == ErrUnauthorized {
			record.WriteAtomic(r.Cfg.StateDir(), awaitingFlag, []byte("401"), 0o600)
		}
		if !lost {
			lost = true
			record.SetContactLost(r.Cfg.StateDir(), r.Now())
			r.logf("contact lost: %v", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		if wait *= 2; wait > time.Duration(r.Cfg.BackoffCapSeconds)*time.Second {
			wait = time.Duration(r.Cfg.BackoffCapSeconds) * time.Second
		}
	}
}
