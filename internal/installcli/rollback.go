package installcli

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// rollback is underswell rollback [--broken|--after-landing]: one level back, to the release before
// the last upgrade, with that upgrade's backup, under the lock. Every phase is entered, run and
// finished in order; a stop leaves the journal open and underswell rollback resumes it.
func rollback(ctx context.Context, std IO, env Env, c Command) error {
	unlock, err := holdLock(env.StateDir)
	if err != nil {
		return err
	}
	defer unlock()
	// An open journal is finished as it is: refusing it would leave the installation between two releases.
	if _, open, err := LoadJournal(env.StateDir); err != nil || !open {
		if err := errors.Join(err, refuseProjectless(env)); err != nil {
			return fmt.Errorf("STOP check: %w", err)
		}
	}
	u, err := beginRollback(ctx, std, env, c)
	if err != nil {
		return fmt.Errorf("STOP check: %w; nothing was changed", err)
	}
	steps := []func() error{u.stopForRollback, u.restore, u.switchBack, u.startOld}
	for i, phase := range rollbackPhases {
		if i <= slices.Index(rollbackPhases, u.j.Done) {
			continue
		}
		if err := u.j.Enter(env.StateDir, phase); err != nil {
			return err
		}
		if err := steps[i](); err != nil {
			return fmt.Errorf("STOP rollback %s: %v; the rollback stays open; next: underswell rollback (resumes it)", phase, err)
		}
		if err := u.j.Finish(env.StateDir, phase); err != nil {
			return err
		}
	}
	if err := CloseJournal(env.StateDir, *u.j); err != nil {
		return err
	}
	u.say("rolled back: %s -> %s; %s is marked rolled back; run one task to finish checking", u.from.Version, u.to.Version, u.known("upgrade"))
	return nil
}
