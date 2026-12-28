package installcli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"underswell/internal/webui"
)

// PlaceConsole checks the bundle in src with the server's own rules (webui.Load: its build must be digest), copies it
// read-only under the data directory, checks the copy the same way and records its build. A copy already placed is
// checked and kept.
func PlaceConsole(stateDir, dataDir, src, digest string) (string, error) {
	dir, err := placeCopy(dataDir, src, digest, false)
	if err != nil {
		return "", err
	}
	return dir, saveWord(stateDir, consoleRecord, digest)
}

// placeCopy is PlaceConsole without the record. With anew a copy that is damaged is made again, not refused.
func placeCopy(dataDir, src, digest string, anew bool) (string, error) {
	if !consolePattern.MatchString(digest) {
		return "", errors.New("the console bundle's digest is sha256:<64 lowercase hex>")
	}
	dir := consolePlace(dataDir, digest)
	if !socketPattern.MatchString(dir) { // the composition mounts it: a plain absolute path
		return "", errors.New("the data directory is not a plain absolute path: the composition cannot mount the bundle")
	}
	src, err := filepath.Abs(src)
	if err != nil {
		return "", err
	}
	if _, err := webui.Load(src, digest); err != nil {
		return "", err
	}
	if _, err := webui.Load(dir, digest); err != nil && anew {
		if err := removeCopy(dir); err != nil {
			return "", err
		}
	}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		err = copyConsole(src, dir, digest)
		if err != nil {
			return "", err
		}
	}
	if _, err := webui.Load(dir, digest); err != nil {
		return "", fmt.Errorf("the placed copy %s: %w; remove it (chmod -R u+w first) and place the bundle again", dir, err)
	}
	return dir, nil
}

// removeCopy removes a placed copy, whose folders are read-only.
func removeCopy(dir string) error {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			return os.Chmod(p, 0o700) // #nosec G302 -- a folder of our own that is removed next
		}
		return nil
	})
	return os.RemoveAll(dir)
}

// copyConsole copies src into a new directory beside dir, checks the copy, makes it read-only and renames it to dir.
func copyConsole(src, dir, digest string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".place-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	root, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := os.CopyFS(tmp, root.FS()); err != nil {
		return err
	}
	if _, err := webui.Load(tmp, digest); err != nil {
		return err
	}
	var dirs []string
	err = filepath.WalkDir(tmp, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir():
			dirs = append(dirs, p)
			return nil
		}
		return os.Chmod(p, 0o444)
	})
	for i := len(dirs) - 1; err == nil && i >= 0; i-- {
		err = os.Chmod(dirs[i], 0o555)
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, dir)
}
