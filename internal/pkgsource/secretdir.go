package pkgsource

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Remove deletes the file of the source id; no file is no error (a source without a credential). Only the ordered
// Service calls it, under the source's lock; a guard keeps it so.
func (d Dir) Remove(id string) error {
	if err := d.check(id); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(d.Path, id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("secrets: the file of " + id + " could not be removed")
	}
	if err := d.sweep(id); err != nil {
		return err
	}
	return syncDir(d.Path)
}
