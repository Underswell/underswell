package pkgsource

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// A change of a credential that did not end leaves a trace in the directory: the mark of a publication that failed
// (.<id>.behind, written by Publish) or a staged file a crash left (.<id>.<random>). Nothing but the lock file
// (.<id>.lock, never deleted) is named .<id>.<something> otherwise. The check refuses a source that has a trace; the
// next successful publication and a removal sweep it.

const behindSuffix = ".behind"

func (d Dir) isTrace(id, name string) bool {
	return strings.HasPrefix(name, "."+id+".") && name != "."+id+".lock"
}

// Unfinished is ErrFileBehind when a change of the credential of the source id did not end. An error names the id.
func (d Dir) Unfinished(id string) error {
	if err := d.check(id); err != nil {
		return err
	}
	es, err := os.ReadDir(d.Path)
	if err != nil {
		return errors.New("secrets: the directory of " + id + " cannot be read")
	}
	for _, e := range es {
		if d.isTrace(id, e.Name()) {
			return fmt.Errorf("%w: source %s has a credential change that did not end", ErrFileBehind, id)
		}
	}
	return nil
}

// markBehind leaves the mark of a failed publication: an empty file, mode 0600, never a link. A mark that cannot be
// left is an error: the caller keeps the staged file, a trace as well.
func (d Dir) markBehind(id string) error {
	f, err := os.OpenFile(filepath.Join(d.Path, "."+id+behindSuffix), os.O_WRONLY|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return errors.New("secrets: the mark of a failed change of " + id + " could not be left")
	}
	return f.Close()
}

// sweep removes every trace of the source id, under its lock, once a publication ended or the file was removed.
func (d Dir) sweep(id string) error {
	es, err := os.ReadDir(d.Path)
	if err != nil {
		return errors.New("secrets: the directory of " + id + " cannot be read")
	}
	for _, e := range es {
		if d.isTrace(id, e.Name()) {
			if err := os.Remove(filepath.Join(d.Path, e.Name())); err != nil {
				return errors.New("secrets: a leftover of " + id + " could not be removed")
			}
		}
	}
	return nil
}
