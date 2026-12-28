package installcli

import (
	"errors"
	"path/filepath"
	"strconv"
)

// projectlessCheck is the record in the state folder of what the read-back compares with: written before
// the migration, removed only when the read-back is right.
const projectlessCheck = "projectless-check"

func (u *upgradeRun) keepCheck() error { return writeWhole(u.env.StateDir, projectlessCheck, u.facts) }

// owed takes the record of an earlier run that changed the database and did not read it back right: this
// run goes on with its facts and from its version.
func (u *upgradeRun) owed() (bool, error) {
	kept := map[string]string{}
	found, err := loadStrict(filepath.Join(u.env.StateDir, projectlessCheck), projectlessCheck, &kept)
	if err != nil || !found {
		return false, err
	}
	from, err := strconv.Atoi(kept["from-schema"])
	if err != nil || kept["rows"] == "" || kept["assignment"] == "" {
		return false, errors.New(projectlessCheck + " in the state folder is not a whole record: nothing was changed")
	}
	if u.n <= from {
		return false, nil
	}
	u.facts, u.n = kept, from
	return true, nil
}
