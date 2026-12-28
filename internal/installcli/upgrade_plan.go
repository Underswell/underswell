package installcli

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
)

// plan is V1 to V3: this command is the placed release's own and hashes to its SHA256SUMS line, its
// linked table is released and is images.txt's, and the run goes forward: another release, and a
// database not newer than this release's schema. It changes nothing.
func (u *upgradeRun) plan() error {
	p, err := readPlaced(releaseDir(u.env, version))
	if err != nil {
		return err
	}
	if !samePath(u.env.Self, filepath.Join(p.Dir, "underswell")) {
		return fmt.Errorf("this command is not the one placed in %s: the release files are not the ones SHA256SUMS lists", p.Dir)
	}
	if err := u.env.Images.Check(); err != nil {
		return err
	}
	same := p.Text["VERSION"] == version && p.Text["SCHEMA"] == strconv.Itoa(schema) && slices.Equal(p.Images, u.env.Images.table())
	for name, ref := range p.Profiles {
		image, err := profileImage(name)
		same = same && err == nil && u.env.Images.profilePull(image) == ref
	}
	if !same {
		return errors.New("the release's table and images.txt disagree")
	}
	if u.to, err = p.side(); err != nil {
		return err
	}
	if u.to.Version == u.from.Version {
		return fmt.Errorf("already %s: nothing to upgrade", version)
	}
	if u.n, err = readDBVersion(u.ctx, u.env); err != nil {
		return err
	}
	if u.n > schema {
		return fmt.Errorf("the database is at %d, newer than this release's %d: this is not an upgrade", u.n, schema)
	}
	u.say("plan: %s -> %s; the database %d -> %d", u.from.Version, u.to.Version, u.n, schema)
	return u.fact("from-schema", strconv.Itoa(u.n))
}
