package runner

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"runtime"
)

// ServerLost is resolve --server-lost --connection <conn>: allowed only when hello answers 401 (runner
// retired or token revoked) or the server cannot be reached. It moves the slot and the execution's
// directory (with any sealed result) to state/quarantine/<time>/ and clears the slot; nothing is
// deleted or sent elsewhere.
func (r *Runner) ServerLost(ctx context.Context, conn string) error {
	return r.serverLostOn(ctx, conn, runtime.GOOS)
}

// serverLostOn is ServerLost on the platform goos: entryError first, then the platform's boundary.
func (r *Runner) serverLostOn(ctx context.Context, conn string, goos string) error {
	if err := r.entryError(goos); err != nil {
		return err
	}
	return r.serverLostWithBoundary(ctx, conn, goos == "darwin")
}

func (r *Runner) serverLostWithBoundary(ctx context.Context, conn string, darwin bool) error {
	if conn != r.Cfg.ConnID {
		return fmt.Errorf("runner: --connection %s is not this runner's connection", conn)
	}
	st, ok, err := r.readSlot(ctx)
	if err != nil || !ok {
		return fmt.Errorf("runner: no readable slot to quarantine: %v", err)
	}
	if err := r.ownSlot(st); err != nil {
		return err
	}
	p, err := r.readPin(ctx, st)
	if err != nil {
		return err
	}
	_, err = r.ask(ctx, p, r.helloMessage())
	if errors.Is(err, ErrPinMismatch) {
		return err
	}
	var unreached *url.Error // no answer at all: a 5xx or a body that does not read is an answer
	if err == nil || !(errors.Is(err, ErrUnauthorized) || errors.As(err, &unreached) && Retryable(err)) {
		return errors.New("runner: the server answers this runner; --server-lost is refused")
	}
	var execDir string
	if st.ExecutionID != "" {
		execDir = r.Cfg.ExecDir(st.ExecutionID)
	}
	return r.quarantineHeldSlot(st, darwin, execDir, func(dir string) {
		r.logf("server lost: the slot and execution %s moved to %s", st.ExecutionID, dir)
	})
}
