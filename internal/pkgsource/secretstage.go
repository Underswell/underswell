package pkgsource

import (
	"errors"
	"os"
	"path/filepath"
)

// Staged is a credential written, synced and closed beside its place, mode 0600, and not yet in place: the service
// commits the revision between Stage and Publish, so a refused or failed commit never replaces the file in place.
// Exactly one of Publish and Discard is called.
type Staged interface {
	// Publish renames the staged file into place and syncs the directory. A failure removes the staged file.
	Publish() error
	// Discard removes the staged file and leaves the place as it was; a file that stays is an error, value-free.
	Discard() error
}

// fileSync (before the commit) and dirSync (after the rename) are variables so that a check can fail each one.
var (
	fileSync = func(f *os.File) error { return f.Sync() }
	dirSync  = syncDir
)

type stagedFile struct {
	dir Dir
	id  string
	tmp string
}

// Only the ordered Service calls Stage, under the source's lock (a guard keeps it so). Stage writes c, with the
// revision it is written for (c.Revision, at least 1: the revision the commit will make), to a new file of mode 0600
// created exclusively beside the place of the source id, synced and closed. An error names the id, never the value.
func (d Dir) Stage(id string, c Credential) (Staged, error) {
	if err := d.check(id); err != nil {
		return nil, err
	}
	if c.Revision < 1 {
		return nil, errors.New("secrets: the file of " + id + " needs the revision it is written for")
	}
	if d.couldMatch(id, c.Revision) {
		if err := d.markBehind(id); err != nil {
			return nil, err
		}
		if err := dirSync(d.Path); err != nil {
			return nil, errors.New("secrets: the mark of " + id + " could not be synced")
		}
	}
	return d.stage(id, c)
}

// stage writes the file form of c, which carries its revision, beside the place of the source id.
func (d Dir) stage(id string, c Credential) (Staged, error) {
	b, err := Encode(c)
	if err != nil {
		return nil, err
	}
	defer clear(b)
	f, err := os.CreateTemp(d.Path, "."+id+".*")
	if err != nil {
		return nil, errors.New("secrets: the file of " + id + " could not be created")
	}
	tmp := f.Name()
	err = f.Chmod(0o600)
	if err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = fileSync(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if rerr := os.Remove(tmp); rerr != nil {
			return nil, errors.New("secrets: the file of " + id + " could not be written and its partial file could not be removed")
		}
		return nil, errors.New("secrets: the file of " + id + " could not be written")
	}
	return &stagedFile{dir: d, id: id, tmp: tmp}, nil
}

func (s *stagedFile) Publish() error {
	if err := os.Rename(s.tmp, filepath.Join(s.dir.Path, s.id)); err != nil {
		if merr := s.dir.markBehind(s.id); merr != nil {
			return errors.New("secrets: the file of " + s.id + " could not be written, no mark could be left, and its staged file is kept")
		}
		if rerr := os.Remove(s.tmp); rerr != nil {
			return errors.New("secrets: the file of " + s.id + " could not be written and its staged file could not be removed")
		}
		return errors.New("secrets: the file of " + s.id + " could not be written")
	}
	if err := dirSync(s.dir.Path); err != nil {
		if merr := s.dir.markBehind(s.id); merr != nil {
			return errors.New("secrets: the file of " + s.id + " is in place, its directory could not be synced and no mark could be left")
		}
		return errors.New("secrets: the file of " + s.id + " is in place but its directory could not be synced")
	}
	if err := s.dir.sweep(s.id); err != nil {
		return errors.New("secrets: the file of " + s.id + " is in place but the traces of earlier changes could not be removed")
	}
	return nil
}

func (s *stagedFile) Discard() error {
	if err := os.Remove(s.tmp); err != nil {
		return errors.New("secrets: the staged file of " + s.id + " could not be removed")
	}
	return nil
}
