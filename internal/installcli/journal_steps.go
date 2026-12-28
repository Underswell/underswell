package installcli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// OpenJournal writes a new journal; one already open is refused.
func OpenJournal(dir string, j *Journal) error {
	if err := j.Check(); err != nil {
		return err
	}
	if old, open, err := LoadJournal(dir); err != nil || open {
		if err == nil {
			err = errors.New(old.openLine() + ": underswell upgrade resumes it")
		}
		return err
	}
	j.Entered, j.Done = "", ""
	return writeWhole(dir, journalName, j)
}

// Enter records that phase begins: the one after the phase done, or the one entered again.
func (j *Journal) Enter(dir, phase string) error {
	p := j.phases()
	next := p[0]
	if i := slices.Index(p, j.Done); i >= 0 && i+1 < len(p) {
		next = p[i+1]
	} else if i >= 0 {
		next = ""
	}
	if phase != next {
		return fmt.Errorf("the %s cannot enter %s after %q", j.Kind, phase, j.Done)
	}
	j.Entered = phase
	return writeWhole(dir, journalName, j)
}

// Finish records that the phase entered is done.
func (j *Journal) Finish(dir, phase string) error {
	if phase != j.Entered || phase == j.Done {
		return fmt.Errorf("the %s cannot finish %s: it entered %q", j.Kind, phase, j.Entered)
	}
	j.Done = phase
	return writeWhole(dir, journalName, j)
}

// Fact records one fact of the run under a lower-case key.
func (j *Journal) Fact(dir, key, value string) error {
	if !factPattern.MatchString(key) {
		return fmt.Errorf("the fact key %q is not lower-case words", key)
	}
	if j.Facts == nil {
		j.Facts = map[string]string{}
	}
	j.Facts[key] = value
	return writeWhole(dir, journalName, j)
}

// CloseJournal moves a journal whose last phase is done into upgrades/ID/journal.json, never over
// an existing one.
func CloseJournal(dir string, j Journal) error {
	if p := j.phases(); j.Done != p[len(p)-1] {
		return fmt.Errorf("the %s is at %q, not done", j.Kind, j.Done)
	}
	history := filepath.Join(dir, "upgrades", j.ID)
	if err := os.MkdirAll(history, 0o700); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(history, "journal.json")); err == nil {
		return fmt.Errorf("upgrades/%s/journal.json exists: the journal stays open", j.ID)
	}
	return os.Rename(filepath.Join(dir, journalName), filepath.Join(history, "journal.json"))
}
