package installcli

import (
	"fmt"
	"strings"
)

// upgradesVolume holds each upgrade's backup under /ID/; the command never removes it.
const upgradesVolume = "uw-upgrades"

// write pipes the output of from into the new file name of the upgrades volume: a one-shot container
// with no network, umask 077 and noclobber, so a file that is there is never written over. The file
// reaches the disk before the journal names it.
func (u *upgradeRun) write(from Cmd, name string) error {
	dir := name[:strings.LastIndex(name, "/")]
	to := docker("run", "--rm", "-i", "--network=none", "--volume="+upgradesVolume+":/u", "--entrypoint=sh", u.env.Images.App,
		"-c", "umask 077 && mkdir -p /u/"+dir+" && set -C && cat > /u/"+name+" && sync /u/"+name)
	a, b, err := u.env.Runner.Pipe(u.ctx, from, to)
	if err != nil {
		return err
	}
	if a.Exit != 0 || b.Exit != 0 {
		return fmt.Errorf("%s did not end: %s %s; the partial file is kept", name, lastLine(a.Stderr), lastLine(b.Stderr))
	}
	return nil
}

// volumeSum is the SHA-256 of a file of the upgrades volume, or empty when it cannot be read.
func (u *upgradeRun) volumeSum(name string) string {
	res, err := u.env.Runner.Run(u.ctx, docker("run", "--rm", "--network=none", "--volume="+upgradesVolume+":/u:ro",
		"--entrypoint=sha256sum", u.env.Images.App, "/u/"+name))
	if f := strings.Fields(res.Stdout); err == nil && res.Exit == 0 && len(f) == 2 && sha256Pattern.MatchString(f[0]) {
		return f[0]
	}
	return ""
}
