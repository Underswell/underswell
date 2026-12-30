package installcli

import (
	"os"
	"path/filepath"
	"strconv"
)

// projectlessForm brings the database of an installation with no registered project from version u.n to this
// release's, with the steps of the normal upgrade. There is no journal: a run that was cut is run again, and it
// reads the version that the database has.
func (u *upgradeRun) projectlessForm(target string) error {
	now := u.n
	owed, err := u.owed()
	if err != nil || !owed && now == schema {
		return err
	}
	u.id = "projectless-to-" + target + "-" + u.env.Now().UTC().Format("20060102T150405Z")
	steps := []func() error{u.room, u.noSessions, u.beforeMigration, u.keepCheck, u.migrate}
	switch {
	case !owed:
		u.facts["from-schema"] = strconv.Itoa(u.n)
	case now == schema:
		steps = []func() error{u.keepCheck, u.readBack}
	default:
		steps = steps[3:]
	}
	// up and login name this version while the read-back is owed.
	u.facts["target"] = target
	// An older command whose upgrade was cut after the migration advises a rollback, which is refused here.
	u.say("migrate: if this run stops or is cut, run underswell upgrade %s again, not underswell rollback", target)
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return os.Remove(filepath.Join(u.env.StateDir, projectlessCheck))
}
