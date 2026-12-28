package installcli

import (
	"fmt"
	"path/filepath"
	"strings"
)

// profileLine reads one line of an older command's version output, image profile NAME: REF, split into fields: the profile
// name and the reference when the name is valid and the reference is by digest.
func profileLine(f []string) (string, string, bool) {
	if len(f) != 4 || f[0] != "image" || f[1] != "profile" {
		return "", "", false
	}
	name := strings.TrimSuffix(f[2], ":")
	return name, f[3], profilePattern.MatchString(name) && imagePattern.MatchString(f[3])
}

// recoverProfiles gives a release folder an older bootstrap made (BOOTSTRAP=yes, before the bootstrap kept the profile
// lines, so images.txt lists none) the language profile images its own command lists: the command, whose SHA-256 is the
// folder's, says them in its version output. A rollback to it then holds the saved selection's image as it does for a
// placed release of that layout. Nothing is written; when the command does not answer the rollback is refused.
func (u *upgradeRun) recoverProfiles(p *placed) error {
	if p.Text["BOOTSTRAP"] != "yes" || len(p.Profiles) != 0 {
		return nil
	}
	res, err := u.env.Runner.Run(u.ctx, Cmd{Name: filepath.Join(p.Dir, "underswell"), Args: []string{"version"}})
	if err != nil || res.Exit != 0 {
		return fmt.Errorf("the command of %s, moved into its folder by an older bootstrap, did not answer version: the language profile image it starts on cannot be known; nothing was changed", p.Text["VERSION"])
	}
	for _, line := range strings.Split(res.Stdout, newline) {
		if name, ref, ok := profileLine(strings.Fields(line)); ok {
			p.Profiles[name] = ref
		}
	}
	return nil
}
