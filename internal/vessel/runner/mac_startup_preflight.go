package runner

import (
	"context"
	"errors"
)

// foreignStartup is the startup preflight's failure when another server instance answered.
type foreignStartup struct{}

func (foreignStartup) Error() string { return "macOS startup preflight failed" }
func (foreignStartup) Unwrap() error { return ErrPinMismatch }

// macStartupPreflight runs the existing preflight checks with the Darwin job account census
// once, for use after held workspace and account recovery and before drain clearing or
// discovery; only when the local checks pass is the hello retried. It refuses a canceled
// context before any work, and refuses cancellation after the checks, an empty result or any
// failed check, always with the same plain text; another server instance is also an ErrPinMismatch.
func (r *Runner) macStartupPreflight(ctx context.Context, freeBytes int64) error {
	failed := errors.New("macOS startup preflight failed")
	if ctx.Err() != nil {
		return failed
	}
	checks := r.preflightChecks(ctx, freeBytes, func(j macJudgment) Check { return r.preflightProcessBoundary(true, j) }, true)
	if ctx.Err() == nil && r.Client.stopped {
		return foreignStartup{}
	}
	if ctx.Err() != nil || !macStartupChecksPass(checks) {
		return failed
	}
	return nil
}

// runWithMacStartup composes the recovery gate with the macOS startup preflight, which runs
// only after held workspace closure and the start census succeed and before drain clearing.
func (r *Runner) runWithMacStartup(ctx context.Context, closeWork func(string) error, startClean, claimClean func() bool, freeBytes int64) error {
	return r.runWithStartupCheck(ctx, closeWork, startClean, claimClean, r.macStartupCheck(ctx, freeBytes))
}

func (r *Runner) macStartupCheck(ctx context.Context, freeBytes int64) func() error {
	return func() error {
		return r.macStartupPreflight(ctx, freeBytes)
	}
}

func macStartupChecksPass(checks []Check) bool {
	if len(checks) == 0 {
		return false
	}
	for _, check := range checks {
		if !check.OK {
			return false
		}
	}
	return true
}
