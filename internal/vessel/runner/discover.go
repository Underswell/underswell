package runner

import (
	"context"
	"errors"
	"time"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// discover makes one claim (the same claim id until an execution or a 204) and runs what it gets.
func (r *Runner) discover(ctx context.Context) error {
	maxTimeout := int(r.expiry.Sub(r.Now()).Seconds()) - r.Cfg.ExpiryMarginSeconds
	if maxTimeout <= 0 {
		r.logf("awaiting_credential: the token expires at %s; renew it", r.expiry.UTC().Format(time.RFC3339))
		pause(ctx, 30*time.Second)
		return nil
	}
	if r.st.Phase != record.ClaimIntent {
		r.st = record.State{Phase: record.ClaimIntent, ClaimID: newUUID()}
		if err := r.save(); err != nil {
			return err
		}
	}
	r.hold("claim_intent")
	cl := wire.Claim{Protocol: wire.Protocol, ClaimID: r.st.ClaimID, WaitSeconds: r.Cfg.ClaimWaitSeconds, MaxTimeoutSeconds: maxTimeout}
	var x *wire.Execution
	err := r.retry(ctx, false, func(ctx context.Context) (err error) { x, err = r.Client.Claim(ctx, cl); return err })
	switch {
	case errors.Is(err, ErrUnauthorized):
		r.logf("awaiting_credential: the server refused the token")
		pause(ctx, 30*time.Second)
		return nil
	case err != nil:
		return err
	case x == nil:
		r.st = record.State{}
		return r.Store.Clear()
	case x.ClaimID != r.st.ClaimID:
		return r.block("disagreement: execution " + x.ExecutionID + " came with claim id " + x.ClaimID + ", not " + r.st.ClaimID)
	}
	return r.accept(ctx, *x)
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
