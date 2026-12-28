package installcli

import "fmt"

// profileNote says why there is no language profile to choose: the dynamic sandbox installs a project's toolchains and
// dependencies when its first task needs them, so no start holds a profile image.
const profileNote = "language toolchains are installed on first use; no image to choose"

// savedProfileNote tells what a start does with a profile selection saved by an older release: nothing. It is empty
// without a record or with a record that is not a profile name; it reads and never rewrites the record.
func savedProfileNote(dir string) string {
	saved, err := LoadProfile(dir)
	if err != nil || saved == "" {
		return ""
	}
	return fmt.Sprintf("the saved selection %q is ignored and left as it is; underswell profile none removes it", saved)
}
