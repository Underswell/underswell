package toolimage

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
)

var (
	errMake   = errors.New("toolimage: the image mirror's private directory could not be made")
	errRemove = errors.New("toolimage: the image mirror's private directory could not be removed")
)

// parent is this package's own directory inside a trusted place, uw-im1-<uid> (mode 0700, the user's own, a tmpfs, no
// link), made when create is set: every pull directory lives in it.
func (l pullPlace) parent(base string, create bool) (string, bool) {
	p := filepath.Join(base, "uw-im1-"+strconv.Itoa(l.uid))
	if create {
		if err := os.Mkdir(p, 0o700); err != nil && !os.IsExist(err) {
			return p, false
		}
	}
	fi, uid, ok := dirInfo(p)
	return p, ok && uid == l.uid && fi.Mode().Perm() == 0o700 && l.onTmpfs(p)
}

// open writes the configuration of one pull to a private directory (mode 0700, the file 0600) made in the parent on a
// verified tmpfs of the engine's user (pullPlace.bases: no other place, no fallback) and returns the directory with its
// remover, which may be called again. From the moment the directory exists a deferred cleanup removes it on every error and on a panic; a
// removal that fails is a fixed text. Its errors are fixed texts.
func (m Mirror) open(host string) (_ string, _ func() error, err error) {
	b, err := m.config(host)
	if err != nil {
		return "", nil, err
	}
	defer clear(b)
	l := m.where()
	bases := l.bases(true)
	if len(bases) == 0 {
		return "", nil, errNoTmpfs
	}
	par, ok := l.parent(bases[0], true)
	if !ok {
		return "", nil, errNoTmpfs
	}
	d, err := os.MkdirTemp(par, "uw-pull-")
	if err != nil {
		return "", nil, errMake
	}
	remove := func() error {
		if l.rm(d) != nil {
			return errRemove
		}
		return nil
	}
	done := false
	defer func() {
		if done {
			return
		}
		if rerr := remove(); rerr != nil && err != nil {
			err = rerr
		}
	}()
	if fi, uid, isDir := dirInfo(d); !isDir || uid != l.uid || fi.Mode().Perm() != 0o700 || !l.onTmpfs(d) {
		return "", nil, errNoTmpfs
	}
	f, err := os.OpenFile(filepath.Join(d, "config.json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = f.Write(b)
		if c := f.Close(); err == nil {
			err = c
		}
	}
	if err != nil {
		return "", nil, errors.New("toolimage: the image mirror's configuration could not be written")
	}
	done = true
	return d, remove, nil
}
