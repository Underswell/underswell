package installcli

import (
	"fmt"
	"path/filepath"
)

// releaseName is the release record in the state directory. It holds no secret.
const releaseName = "release.json"

// UpgradeMark is the last upgrade: its ID and whether it was rolled back.
type UpgradeMark struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// ReleaseRecord is release.json: the current release, the one before it, and the last upgrade.
type ReleaseRecord struct {
	Current     ReleaseSide  `json:"current"`
	Previous    *ReleaseSide `json:"previous,omitempty"`
	LastUpgrade *UpgradeMark `json:"last_upgrade,omitempty"`
}

// Check refuses a record with a side or a mark that is not exact.
func (r ReleaseRecord) Check() error {
	if err := r.Current.Check(); err != nil {
		return err
	}
	if r.Previous != nil {
		if err := r.Previous.Check(); err != nil {
			return err
		}
	}
	if m := r.LastUpgrade; m != nil && (!idPattern.MatchString(m.ID) || (m.State != "upgraded" && m.State != "rolled-back")) {
		return fmt.Errorf("the last upgrade %q is not an upgrade ID with the state upgraded or rolled-back", m.ID)
	}
	return nil
}

// LoadRelease reads release.json of dir, strictly. No record is (zero, false, nil).
func LoadRelease(dir string) (ReleaseRecord, bool, error) {
	var r ReleaseRecord
	found, err := loadStrict(filepath.Join(dir, releaseName), "the release record", &r)
	if err == nil && found {
		err = r.Check()
	}
	return r, found && err == nil, err
}

// SaveRelease writes release.json of dir whole: a temporary file, fsync, rename, and the directory.
func SaveRelease(dir string, r ReleaseRecord) error {
	if err := r.Check(); err != nil {
		return err
	}
	return writeWhole(dir, releaseName, r)
}
