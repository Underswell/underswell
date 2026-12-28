package installcli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// switchBack is R5: the records the backup copied are put back whole (a newer release may have
// written a field the previous one refuses), release.json after them; then the link names the
// previous release's command and release.json is written: current the previous release, previous the
// newer one, the upgrade marked rolled back. Each write can be made again.
func (u *upgradeRun) switchBack() error {
	dir := filepath.Join(u.env.StateDir, "upgrades", u.known("upgrade"), "records")
	names, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return err
	}
	for _, path := range names {
		name := filepath.Base(path)
		if name == releaseName || name == journalName {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := writeWhole(u.env.StateDir, name, json.RawMessage(raw)); err != nil {
			return err
		}
	}
	if err := switchLink(u.env.Link, filepath.Join(releaseDir(u.env, u.to.Version), "underswell")); err != nil {
		return err
	}
	newer := u.from
	r := ReleaseRecord{Current: u.to, Previous: &newer, LastUpgrade: &UpgradeMark{ID: u.known("upgrade"), State: "rolled-back"}}
	if err := SaveRelease(u.env.StateDir, r); err != nil {
		return err
	}
	u.say("switched back: %s runs %s; %d records of %s put back", u.env.Link, u.to.Version, len(names), u.known("upgrade"))
	return nil
}

// recordsAsBackedUp is part of R1: every record the backup copied still hashes as it did.
func (u *upgradeRun) recordsAsBackedUp(upgrade string, facts map[string]string) error {
	for key, sum := range facts {
		name, ok := strings.CutPrefix(key, "record-")
		if !ok {
			continue
		}
		if got, err := fileSHA256(filepath.Join(u.env.StateDir, "upgrades", upgrade, "records", name+".json")); err != nil || got != sum {
			return fmt.Errorf("the record copy %s.json of %s is not the one backed up", name, upgrade)
		}
	}
	return nil
}
