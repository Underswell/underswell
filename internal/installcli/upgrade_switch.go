package installcli

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// switchOver is S0 and S1: the database at this release's schema with the model assignment of M1;
// then the command's link renamed to this release's, release.json written whole (current this
// release, previous the one it upgrades from, the last upgrade), and the login records given the
// identity images V5 built. Each write can be made again.
func (u *upgradeRun) switchOver() error {
	if n, err := readDBVersion(u.ctx, u.env); err != nil || n != schema {
		return fmt.Errorf("the database is at %d, not %d: nothing was switched", n, schema)
	}
	if a, err := sqlText(u.ctx, u.env, "read the model assignment", sqlAssignment); err != nil || a != u.known("assignment") {
		return fmt.Errorf("the current model assignment is %s, not %s as at the migration: nothing was switched", a, u.known("assignment"))
	}
	if err := switchLink(u.env.Link, filepath.Join(releaseDir(u.env, u.to.Version), "underswell")); err != nil {
		return err
	}
	from := u.from
	r := ReleaseRecord{Current: u.to, Previous: &from, LastUpgrade: &UpgradeMark{ID: u.id, State: "upgraded"}}
	if err := SaveRelease(u.env.StateDir, r); err != nil {
		return err
	}
	if err := saveIdentities(u.env, u.j.Facts); err != nil {
		return err
	}
	u.say("switched: %s runs %s; release.json names %s as the previous release", u.env.Link, u.to.Version, from.Version)
	return nil
}

// saveIdentities writes the login records that name the identity images which identities found usable.
func saveIdentities(env Env, facts map[string]string) error {
	for key, image := range facts {
		record, ok := strings.CutPrefix(key, "identity-")
		if !ok {
			continue
		}
		name, slot := record, 1
		if n, ok := strings.CutSuffix(record, "-2"); ok {
			name, slot = n, 2
		}
		s := Session{Provider: name, Image: image, Checked: env.Now().UTC().Format(time.RFC3339), Usable: true}
		if err := saveSession(env.StateDir, s, slot); err != nil {
			return err
		}
	}
	return nil
}
