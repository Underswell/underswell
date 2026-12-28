package installcli

import (
	"os"
	"path/filepath"
	"strings"
)

// copyRecords is B3: every record of the state directory (not the journal) is copied into
// upgrades/ID/records/, mode 0600, its SHA-256 a fact: a rollback puts them back.
func (u *upgradeRun) copyRecords() error {
	dir := filepath.Join(u.env.StateDir, "upgrades", u.id, "records")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	names, err := filepath.Glob(filepath.Join(u.env.StateDir, "*.json"))
	if err != nil {
		return err
	}
	copied := 0
	for _, path := range names {
		name := filepath.Base(path)
		if name == journalName {
			continue
		}
		copied++
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			return err
		}
		sum, err := fileSHA256(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if err := u.fact("record-"+strings.TrimSuffix(name, ".json"), sum); err != nil {
			return err
		}
	}
	u.say("backup: %d records in %s", copied, dir)
	return nil
}
