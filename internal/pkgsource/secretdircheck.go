package pkgsource

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

// Dir is the directory of the credential files: one file per source, named by the source's id, mode 0600, in the
// source-secrets volume. Put and Remove are its one writer (design 5.2); ReadCredential its one reader.
type Dir struct{ Path string }

var idForm = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

// check takes an absolute path to a real directory (a link is refused) of mode 0700.
func (d Dir) check(id string) error {
	if !idForm.MatchString(id) {
		return errors.New("secrets: the source id is not a UUID")
	}
	fi, err := os.Lstat(d.Path)
	switch {
	case !filepath.IsAbs(d.Path) || err != nil:
		return errors.New("secrets: the directory is not an absolute path that exists")
	case !fi.IsDir():
		return errors.New("secrets: the directory is not a directory (a link is refused)")
	case fi.Mode().Perm() != 0o700:
		return errors.New("secrets: the directory's mode is not 0700")
	}
	return nil
}

// syncDir makes a rename or a removal durable.
func syncDir(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return errors.New("secrets: the directory could not be synced")
	}
	defer f.Close()
	if err := f.Sync(); err != nil {
		return errors.New("secrets: the directory could not be synced")
	}
	return nil
}
