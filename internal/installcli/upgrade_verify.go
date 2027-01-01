package installcli

import (
	"fmt"
	"strings"
)

// verify is V4 to V8, before anything stops: every image of this release held by its digest (the
// old release's stay on the daemon for a rollback), the same PostgreSQL major, an entry for every
// model assignment key of this release, the identity images of the connected providers with a
// usable session, the room for the backup, and the drain preview while the application runs: no
// attempt, and the drain check of the new image.
func (u *upgradeRun) verify() error {
	for _, image := range u.env.Images.table() {
		if err := holdImage(u, image); err != nil {
			return err
		}
	}
	a, err := u.postgresMajor(u.from.Images[1])
	if err != nil {
		return err
	}
	b, err := u.postgresMajor(u.to.Images[1])
	if err != nil {
		return err
	}
	if a == "" || a != b {
		return fmt.Errorf("the database image moves PostgreSQL %q to %q: a major change is not an upgrade this command makes", a, b)
	}
	u.say("images: the images of %s are on the daemon by digest", u.to.Version)
	if err := u.coveredKeys(); err != nil {
		return err
	}
	if err := u.identities(); err != nil {
		return err
	}
	if err := u.runtimes(); err != nil {
		return err
	}
	if err := u.room(); err != nil {
		return err
	}
	if err := u.noAttempt(); err != nil { // V7, and V8 in the drain check's item 1
		return err
	}
	return u.drainCheck(u.env.Images.App, u.from.Images[2], u.workflow())
}

// holdImage pulls image by its digest when the daemon lacks it, then requires the daemon to name it
// by that digest.
func holdImage(u *upgradeRun, image string) error {
	if err := ensureImage(u.ctx, u.env, image); err != nil {
		return err
	}
	_, digest, _ := strings.Cut(image, "@")
	res, err := u.env.Runner.Run(u.ctx, docker("image", "inspect", "--format", "{{.Id}}", image))
	if err != nil {
		return err
	}
	held, err := inspectPresence("image", image, res)
	if err != nil {
		return err
	}
	if !held || strings.TrimSpace(res.Stdout) != digest {
		return fmt.Errorf("%s does not resolve to %s", image, digest)
	}
	return nil
}

// postgresMajor is the PG_MAJOR of a database image on the daemon, or empty when the daemon has no such image;
// an inspection that fails for any other reason is an error.
func (u *upgradeRun) postgresMajor(image string) (string, error) {
	res, err := u.env.Runner.Run(u.ctx, docker("image", "inspect", "--format", "{{range .Config.Env}}{{println .}}{{end}}", image))
	if err != nil {
		return "", err
	}
	if held, err := inspectPresence("image", image, res); err != nil || !held {
		return "", err
	}
	for _, line := range strings.Split(res.Stdout, newline) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "PG_MAJOR="); ok {
			return v, nil
		}
	}
	return "", nil
}
