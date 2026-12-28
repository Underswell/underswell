package installcli

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// setInsecure lists host in the insecure-registries of the daemon.json at path (on) or takes it out, and says
// whether the file changed. A file that is a link or not a regular file, or that editInsecure cannot read, is left
// alone. The new text goes to a temporary file in the same directory (the old mode, else 0644), is synced and then
// renamed over the old one, so the daemon never reads half a file. Taking a host out of a file that is not there
// writes nothing.
func setInsecure(path, host string, on bool) (bool, error) {
	mode := fs.FileMode(0o644)
	doc, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if !on {
			return false, nil
		}
	case err != nil:
		return false, errors.New("daemon.json could not be read")
	default:
		fi, err := os.Lstat(path)
		if err != nil || !fi.Mode().IsRegular() {
			return false, errors.New("daemon.json is not a plain file: it was not changed")
		}
		mode = fi.Mode().Perm()
	}
	out, err := editInsecure(doc, host, on)
	if err != nil || bytes.Equal(out, doc) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, errors.New("the directory of daemon.json could not be made")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".daemon.json-")
	if err != nil {
		return false, errors.New("daemon.json could not be written")
	}
	_, werr := tmp.Write(out)
	serr := tmp.Sync()
	cerr := tmp.Close()
	if err := errors.Join(werr, serr, cerr, os.Chmod(tmp.Name(), mode)); err != nil {
		os.Remove(tmp.Name())
		return false, errors.New("daemon.json could not be written")
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return false, errors.New("daemon.json could not be replaced")
	}
	return true, nil
}
