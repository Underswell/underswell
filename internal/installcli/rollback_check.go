package installcli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// checkBackup is R1 with the releases read: the previous release's images resolve (pulled by digest when
// pruned; offline it refuses here, before anything changed), the language profile image a saved
// selection makes the previous release start on resolves too, and the dump, the bundle, its shallow file
// and the record copies of the upgrade hash as the backup recorded them.
func (u *upgradeRun) checkBackup(upgrade string, facts map[string]string) error {
	for _, image := range u.to.Images {
		if err := holdImage(u, image); err != nil {
			return err
		}
	}
	if err := u.legacyProfile(); err != nil {
		return err
	}
	for _, f := range []string{"dump", "bundle", "shallow"} {
		if name := facts[f]; name != "" && u.volumeSum(name) != facts[f+"-sha256"] {
			return fmt.Errorf("the %s %s does not hash as %s recorded it", f, name, upgrade)
		}
	}
	return u.recordsAsBackedUp(upgrade, facts)
}

// landed is R2: the project volume's refs against the bundle's. The refusal says only that they differ and names
// no cause; with --after-landing the rollback goes on.
func (u *upgradeRun) landed(upgrade string, facts map[string]string, flag string) error {
	project, registered, err := u.bundleProject(upgrade, facts["bundle-project"])
	if err != nil || !registered || facts["heads-sha256"] == "" {
		return err
	}
	res, err := u.env.Runner.Run(u.ctx, recipe{project: project}.inspect()) // asked first: a run would make a missing volume
	if err != nil {
		return err
	}
	if present, err := inspectPresence("volume", project.Volume(), res); err != nil {
		return err
	} else if !present {
		return fmt.Errorf("the volume %s of project %s is not there; nothing was changed", project.Volume(), project.Name)
	}
	heads, err := u.heads(project)
	switch {
	case err != nil:
		return err
	case heads == facts["heads-sha256"]:
		return nil
	case flag != "--after-landing":
		return errors.New("the Git refs of project " + project.Name + "'s repository differ from those recorded " +
			"at the upgrade; next: fix forward, or underswell rollback --after-landing")
	}
	if n, err := readDBVersion(u.ctx, u.env); err != nil {
		return err
	} else if n == u.to.Schema {
		u.say("after landing: %s uses the same database form: nothing is put back or set aside, and the work done "+
			"since the upgrade stays in the database", u.to.Version)
		return nil
	}
	u.say("after landing: what was written after the dump of %s stays in the kept database", upgrade)
	return nil
}

// bundleProject is the project whose repository the backup bundled: the name it recorded, else the one in its copy
// of the registration record, else the active one.
func (u *upgradeRun) bundleProject(upgrade, name string) (Registration, bool, error) {
	if name != "" {
		return Registration{Name: name}, true, CheckName(name)
	}
	reg, found, err := LoadRegistration(filepath.Join(u.env.StateDir, "upgrades", upgrade, "records"))
	if err != nil || found {
		return reg, found, err
	}
	return LoadRegistration(u.env.StateDir)
}

// legacyProfile is R1 for a release that still starts on a saved language profile (one placed before B1, or bootstrapped
// from an older command, lists the profile images in images.txt): its own up reads the record and pulls the selection's
// image, so a record it would reject and a selection that does not resolve are refused here, before anything stops. The
// listed reference is checked (name@sha256:digest, the repository of that release's sandbox image) before Docker sees it.
// A release without profile lines never reads the record, so a bad record does not matter to it.
func (u *upgradeRun) legacyProfile() error {
	if len(u.legacy) == 0 {
		return nil
	}
	name, err := LoadProfile(u.env.StateDir)
	if err != nil {
		return fmt.Errorf("the saved language profile record cannot be read: %w; %s would refuse to start on it; next: underswell profile none, then underswell rollback", err, u.to.Version)
	}
	if name == "" {
		return nil
	}
	ref, ok := u.legacy[name]
	if !ok {
		return fmt.Errorf("the saved language profile %q has no image in %s, which would refuse to start on it; next: underswell profile none, then underswell rollback", name, u.to.Version)
	}
	if err := u.legacyRef(ref); err != nil {
		return fmt.Errorf("the saved language profile %q lists %q in %s: %w; next: underswell profile none, then underswell rollback", name, ref, u.to.Version, err)
	}
	if err := holdImage(u, ref); err != nil {
		return fmt.Errorf("the saved language profile %q needs %s, which %s starts on: %w; next: underswell profile none, then underswell rollback", name, ref, u.to.Version, err)
	}
	return nil
}

// legacyRef refuses a profile image reference that is not by digest or not of the repository of the sandbox image the
// older release lists: nothing else is ever handed to Docker.
func (u *upgradeRun) legacyRef(ref string) error {
	if !imagePattern.MatchString(ref) {
		return errors.New("it is not name@sha256:digest")
	}
	if len(u.to.Images) < 4 || strings.Split(ref, "@")[0] != strings.Split(u.to.Images[3], "@")[0] {
		return errors.New("it is not an image of the repository of the sandbox image that release lists")
	}
	return nil
}
