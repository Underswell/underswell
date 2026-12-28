package runner

import (
	"errors"
	"path/filepath"
	"runtime"

	"underswell/internal/vessel/record"
)

// errBlocked is a stop of discovery: logged, kept in the record, moved on only by an administrator.
var errBlocked = errors.New("runner: discovery stopped")

// block stops discovery for reason; the record (when one exists) keeps the reason for status.
func (r *Runner) block(reason string) error {
	r.logf("DISCOVERY STOPPED: %s", reason)
	if r.st.Phase != "" {
		r.st.Blocked = reason
		if err := r.save(); err != nil {
			return err
		}
	}
	return errBlocked
}

// checkFreshGuard runs the optional fresh guard of manual Windows resolve (the native census,
// asked again for each local write). Every other path passes nil, which checks nothing.
func checkFreshGuard(guard func() error) error {
	if guard == nil {
		return nil
	}
	return guard()
}

// releasePlatform is runtime.GOOS: it selects the release rule of confirmRelease.
var releasePlatform = runtime.GOOS

// confirmRelease requires a confirmed termination before a delivered slot is released. On Linux
// and Darwin it observes the census again. On Windows a step's processes live in owned Job Objects
// that Run closes and confirms (Report.Confirmed) before the result is sealed, and
// executor.Confirmed has no evidence there (always false), so release relies on that sealed
// confirmation.
func (r *Runner) confirmRelease() error { return r.confirmReleaseGuarded(nil) }

// confirmReleaseGuarded is confirmRelease with an optional fresh guard, asked immediately before
// the block that an unconfirmed termination saves.
func (r *Runner) confirmReleaseGuarded(guard func() error) error {
	if releasePlatform == "windows" || r.jobAccountConfirmed() {
		return nil
	}
	if err := checkFreshGuard(guard); err != nil {
		return err
	}
	r.st.TerminationUnconfirmed = true
	return r.block("termination_unconfirmed during release of " + r.st.ExecutionID)
}

// release confirms termination, then clears the delivered slot and prunes old executions.
func (r *Runner) release() error { return r.releaseGuarded(nil) }

// releaseGuarded is release with an optional fresh guard, asked before the prune and again after
// the prune and its logging, immediately before the clear: a refusal keeps the delivered slot.
func (r *Runner) releaseGuarded(guard func() error) error {
	if err := r.confirmReleaseGuarded(guard); err != nil {
		return err
	}
	if err := checkFreshGuard(guard); err != nil {
		return err
	}
	root := filepath.Join(r.Cfg.StateDir(), "connections", r.Cfg.ConnID, "exec")
	if err := record.Prune(root, r.Cfg.Retain, ""); err != nil {
		r.logf("retention: %v", err)
	}
	if err := checkFreshGuard(guard); err != nil {
		return err
	}
	if err := r.Store.Clear(); err != nil {
		return err
	}
	r.st = record.State{}
	return nil
}
