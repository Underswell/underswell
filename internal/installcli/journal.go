package installcli

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
)

// journalName is the journal of an open upgrade or rollback in the state directory: present only
// while one is open. It holds no secret.
const journalName = "upgrade.json"

// The phases, in order. A journal enters the phase after the one it finished, or enters again the
// phase it entered and did not finish.
var (
	upgradePhases  = []string{"planned", "verified", "stopped", "backed-up", "migrated", "switched", "started", "healthy"}
	rollbackPhases = []string{"stopped", "restored", "switched-back", "started"}
)

var factPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Journal is upgrade.json: what runs, from which release to which, the phase entered and the
// phase done, and the facts the steps recorded (backup names and digests, counts, image digests).
type Journal struct {
	Kind    string            `json:"kind"`
	ID      string            `json:"id"`
	From    string            `json:"from"`
	To      string            `json:"to"`
	Entered string            `json:"phase_entered"`
	Done    string            `json:"phase_done"`
	Facts   map[string]string `json:"facts,omitempty"`
}

func (j Journal) phases() []string {
	if j.Kind == "rollback" {
		return rollbackPhases
	}
	return upgradePhases
}

// Check refuses a journal that is not exact.
func (j Journal) Check() error {
	ok := (j.Kind == "upgrade" || j.Kind == "rollback") && idPattern.MatchString(j.ID) &&
		versionPattern.MatchString(j.From) && versionPattern.MatchString(j.To) &&
		(j.Entered == "" || slices.Contains(j.phases(), j.Entered)) && (j.Done == "" || slices.Contains(j.phases(), j.Done))
	for k := range j.Facts {
		ok = ok && factPattern.MatchString(k)
	}
	if !ok {
		return fmt.Errorf("the journal %q is not an upgrade or rollback with an ID, two releases and its phases", j.ID)
	}
	return nil
}

// LoadJournal reads the open journal of dir, strictly. No journal is (zero, false, nil).
func LoadJournal(dir string) (Journal, bool, error) {
	var j Journal
	found, err := loadStrict(filepath.Join(dir, journalName), "the upgrade journal", &j)
	if err == nil && found {
		err = j.Check()
	}
	return j, found && err == nil, err
}

// openLine says which journal is open and at which phase.
func (j Journal) openLine() string {
	phase := j.Entered
	if phase == "" {
		phase = j.phases()[0]
	}
	return fmt.Sprintf("the %s from %s to %s is open (phase %s)", j.Kind, j.From, j.To, phase)
}
