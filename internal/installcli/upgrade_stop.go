package installcli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// stop ends a refused step. Before the switch, while the database is still at the version the upgrade
// found, the stopped containers of the old release start again and the journal is closed as stopped:
// nothing was changed. Otherwise nothing is undone: the journal stays open and the command names the two
// ways on.
func (u *upgradeRun) stop(phase string, cause error) error {
	n, err := readDBVersion(u.ctx, u.env)
	found := err == nil && strconv.Itoa(n) == u.known("from-schema")
	if found && !u.pending && slices.Index(upgradePhases, phase) < slices.Index(upgradePhases, "switched") {
		state, next := u.from.Version+" was started again", "underswell upgrade "+u.to.Version+" when the reason is fixed"
		app, deliver := u.startAgain()
		if app != nil {
			state, next = fmt.Sprintf("%s was not started (%v)", u.from.Version, app), "underswell up, then "+next
		} else if deliver != nil {
			state += fmt.Sprintf(", but %s was not (%v)", deliverContainer, deliver)
		}
		if kept := u.abandon(phase); kept != nil {
			state, next = fmt.Sprintf("%s, the upgrade's journal could not be closed (%v)", state, kept), "underswell upgrade when that is fixed"
		}
		return fmt.Errorf("STOP %s: %v; state: %s, the database is at %d, nothing was changed; next: %s", phase, cause, state, n, next)
	}
	switch {
	case err != nil:
		return fmt.Errorf("STOP %s: %v; state: the database's version could not be read; next: underswell upgrade (resume) or underswell rollback", phase, cause)
	case found && u.pending: // nothing starts under a migration
		return fmt.Errorf("STOP %s: %v; state: a migration may still be ending, the database is at %d; next: underswell upgrade in a minute, or underswell rollback", phase, cause, n)
	case found:
		return fmt.Errorf("STOP %s: %v; state: the database is at %d, nothing was migrated; next: underswell rollback or underswell upgrade (resume)", phase, cause, n)
	}
	return fmt.Errorf("STOP %s: %v; state: the database IS MIGRATED to %d; next: underswell rollback (restores the dump of %s) or underswell upgrade (goes on)",
		phase, cause, n, u.id)
}

// startAgain starts the old release's containers again and says why the application, or only the delivery
// container, did not start.
func (u *upgradeRun) startAgain() (app, deliver error) {
	_, registered, err := LoadRegistration(u.env.StateDir)
	if err != nil {
		return err, nil
	}
	if !registered {
		return errors.New("no project is registered"), nil
	}
	start := func(names ...string) error {
		_, err := must(u.ctx, u.env.Runner, "start", docker(append([]string{"start"}, names...)...))
		return err
	}
	if both := start(appContainer, deliverContainer); both != nil {
		if app = start(appContainer); app == nil {
			deliver = both
		}
	}
	return app, deliver
}

// abandon moves the journal of an upgrade that changed nothing into its history as stopped.json.
func (u *upgradeRun) abandon(phase string) error {
	history := filepath.Join(u.env.StateDir, "upgrades", u.id)
	if err := os.MkdirAll(history, 0o700); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(history, "stopped.json")); err == nil {
		return errors.New("upgrades/" + u.id + "/stopped.json exists: the journal stays open")
	}
	if err := u.fact("stopped-at", phase); err != nil {
		return err
	}
	return os.Rename(filepath.Join(u.env.StateDir, journalName), filepath.Join(history, "stopped.json"))
}
