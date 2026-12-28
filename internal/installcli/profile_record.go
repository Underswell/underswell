package installcli

import "regexp"

// profileRecord is the chosen language profile in the state directory, no secret. No record: the server's default image is
// the table's core image (a task of a language runs in the image composed for it).
const profileRecord = "profile"

var profilePattern = regexp.MustCompile("^[a-z]{1,20}$")

// LoadProfile reads the record of dir: empty when there is none.
func LoadProfile(dir string) (string, error) { return loadWord(dir, profileRecord, profilePattern) }

// SaveProfile records name in dir when this build has its approved image; none removes the record.
func SaveProfile(dir, name string) error {
	if name == "none" {
		return saveWord(dir, profileRecord, "")
	}
	if _, err := profileImage(name); err != nil {
		return err
	}
	return saveWord(dir, profileRecord, name)
}
