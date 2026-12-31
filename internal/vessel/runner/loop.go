package runner

import (
	"context"
	"errors"
	"runtime"
	"time"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// Run checks the mount and validates the slot before closing any held execution workspace.
// On Darwin it then attempts bounded termination of the job account and, after recovery,
// runs the macOS startup preflight; a failed preflight returns before clearing drain. After
// the startup gates pass, Run clears the drain flag, sends hello, and reconciles the slot
// before discovering work. On Darwin the job account must be empty before each discovery.
// A stopped discovery waits for the administrator.
func (r *Runner) Run(ctx context.Context) error { return r.runOn(ctx, runtime.GOOS) }

// runOn is Run on the platform goos: entryError first (the role is known and, on macOS, its accounts are sound), then the
// platform's gates.
func (r *Runner) runOn(ctx context.Context, goos string) error {
	if err := r.entryError(goos); err != nil {
		return err
	}
	if goos != "darwin" {
		return r.runWithAccountGate(ctx, nil, nil)
	}
	return r.runDarwin(ctx, r.terminateJobAccount, r.confirmClaimAccountEmpty)
}

func (r *Runner) confirmClaimAccountEmpty() bool {
	return r.jobAccountConfirmed()
}

// runDarwin composes the account gates with the macOS startup preflight.
func (r *Runner) runDarwin(ctx context.Context, startClean, claimClean func() bool) error {
	return r.runWithMacStartup(ctx, r.closeExecutionWorkspace, startClean, claimClean, 2<<30)
}

// runWithAccountGate supplies the runner's workspace closure and the two job account gates.
func (r *Runner) runWithAccountGate(ctx context.Context, startClean, claimClean func() bool) error {
	return r.runWithWorkspaceGate(ctx, r.closeExecutionWorkspace, startClean, claimClean)
}

// runWithWorkspaceGate calls closeWork for a held slot past claim_intent after validating the
// mount and slot connection. It calls startClean once when supplied, even if closeWork fails.
// A busy account marks a held slot termination_unconfirmed and leaves an empty slot free.
// A closure failure returns before clearing drain or contacting C1 and includes any account hold
// error. An account failure alone waits for the administrator. When supplied, claimClean runs
// before each discovery attempt.
func (r *Runner) runWithWorkspaceGate(ctx context.Context, closeWork func(string) error, startClean, claimClean func() bool) error {
	return r.runWithStartupCheck(ctx, closeWork, startClean, claimClean, nil)
}

// runWithStartupCheck behaves as runWithWorkspaceGate but, when check is supplied, calls it
// once after a successful closure and start census and before clearing drain. A check error
// is returned immediately, leaving drain set and the slot untouched.
func (r *Runner) runWithStartupCheck(ctx context.Context, closeWork func(string) error, startClean, claimClean func() bool, check func() error) error {
	if err := CheckMount(r.MountInfo, r.Cfg.Mount); err != nil {
		return err
	}
	st, ok, err := r.readSlot(ctx)
	if err != nil {
		return err
	}
	if ok {
		if err := r.ownSlot(st); err != nil {
			return err
		}
	}
	r.st = st
	var closeErr error
	if ok && st.Phase != record.ClaimIntent {
		closeErr = closeWork(st.ExecutionID)
	}
	err = closeErr
	if startClean != nil && !startClean() {
		err = errors.Join(closeErr, r.blockUnconfirmedAccount("at start"))
	}
	if closeErr != nil {
		return err
	}
	if err == nil {
		// A startup check that met another server instance keeps the service up, below: a new
		// process would send the token to it again.
		if err = checkStartup(check); err != nil && !errors.Is(err, ErrPinMismatch) {
			return err
		}
	}
	if err == nil {
		if was, err := record.ClearDrain(r.Cfg.StateDir()); err != nil {
			return err
		} else if was {
			r.logf("the drain flag was cleared at start")
		}
		var hello wire.HelloReply
		var p pin
		if p, err = r.readPin(ctx, r.st); err == nil {
			err = r.retry(ctx, true, func(ctx context.Context) (err error) { hello, err = r.hello(ctx, p); return err })
		}
		if err == nil {
			err = r.reconcile(ctx, hello)
		}
	}
	for err == nil && ctx.Err() == nil {
		switch {
		case r.st.Blocked != "":
			err = errBlocked
		case record.Draining(r.Cfg.StateDir()):
			pause(ctx, time.Second)
		case claimClean != nil && !claimClean():
			err = r.blockUnconfirmedAccount("before a claim")
		default:
			err = r.discover(ctx)
		}
	}
	if ctx.Err() == nil {
		r.logf("discovery stopped: %v; waiting for the administrator", err)
		<-ctx.Done()
	}
	return nil
}

func checkStartup(check func() error) error {
	if check == nil {
		return nil
	}
	return check()
}

func (r *Runner) blockUnconfirmedAccount(when string) error {
	if r.st.Phase != "" {
		r.st.TerminationUnconfirmed = true
	}
	return r.block("termination_unconfirmed " + when + ": processes of the job account remain; stop the service, then resolve")
}
