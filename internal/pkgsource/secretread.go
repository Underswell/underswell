package pkgsource

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// ErrNoCredential: the source has no credential file.
var ErrNoCredential = errors.New("secrets: the source has no credential file")

// maxFile bounds a credential file: the head, the kind, a username of 256 bytes and a value of 4096.
const maxFile = 8192

// ReadCredential is the one reader of a credential file, for the preparation only: the engine renders the source's
// configuration from it onto the prepare's tmpfs (design 5.4). No API route, console page, host command or log path
// reads a value back (5.2: write-only); an architecture check of this package pins who may call it. A link, a file
// whose mode is not 0600 and a file larger than the form are refused.
func ReadCredential(d Dir, id string) (Credential, error) {
	if err := d.check(id); err != nil {
		return Credential{}, err
	}
	f, err := os.OpenFile(filepath.Join(d.Path, id), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return Credential{}, ErrNoCredential
	}
	if err != nil {
		return Credential{}, errors.New("secrets: the file of " + id + " cannot be opened (a link is refused)")
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
		return Credential{}, errors.New("secrets: the file of " + id + " is not a regular file of mode 0600")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	defer clear(b)
	if err != nil || len(b) > maxFile {
		return Credential{}, errors.New("secrets: the file of " + id + " cannot be read or is too large")
	}
	return Decode(b)
}
