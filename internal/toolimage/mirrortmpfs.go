package toolimage

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// pullPlace is where mirror pulls make their private directories (a nil function is the real one).
type pullPlace struct {
	runtime, shm string // $XDG_RUNTIME_DIR and /dev/shm
	uid          int
	tmpfs        func(path string) bool
	removeAll    func(path string) error
}

var errNoTmpfs = errors.New("toolimage: the image mirror needs a private directory on a tmpfs of the engine's user, and there is none")

// isTmpfs: statfs says the path is on a tmpfs.
func isTmpfs(path string) bool {
	var s unix.Statfs_t
	return unix.Statfs(path, &s) == nil && int64(s.Type) == unix.TMPFS_MAGIC
}

func (l pullPlace) onTmpfs(path string) bool {
	if l.tmpfs != nil {
		return l.tmpfs(path)
	}
	return isTmpfs(path)
}

func (l pullPlace) rm(path string) error {
	if l.removeAll != nil {
		return l.removeAll(path)
	}
	return os.RemoveAll(path)
}

// dirInfo is a directory itself (no link followed): its information and owner.
func dirInfo(path string) (os.FileInfo, int, bool) {
	fi, err := os.Lstat(path)
	if err != nil || !fi.IsDir() {
		return nil, 0, false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil, 0, false
	}
	return fi, int(st.Uid), true
}

// bases are the places a pull's private parent may be made in, the best first: $XDG_RUNTIME_DIR when
// absolute, the user's own, usable by its owner (rwx), not writable by others and a tmpfs (alone when create is set);
// else a private directory (0700, the user's own, a tmpfs) of /dev/shm, made when create is set. Nothing else.
func (l pullPlace) bases(create bool) []string {
	var out []string
	if fi, uid, ok := dirInfo(l.runtime); ok && filepath.IsAbs(l.runtime) && uid == l.uid && fi.Mode().Perm()&0o722 == 0o700 && l.onTmpfs(l.runtime) {
		out = append(out, l.runtime)
		if create {
			return out
		}
	}
	fi, uid, ok := dirInfo(l.shm)
	if !ok || (uid != 0 && uid != l.uid) || (fi.Mode().Perm()&0o022 != 0 && fi.Mode()&os.ModeSticky == 0) || !l.onTmpfs(l.shm) {
		return out
	}
	sub := filepath.Join(l.shm, "uw-pulls-"+strconv.Itoa(l.uid))
	if create {
		if err := os.Mkdir(sub, 0o700); err != nil && !os.IsExist(err) {
			return out
		}
	}
	if fi, uid, ok := dirInfo(sub); ok && uid == l.uid && fi.Mode().Perm() == 0o700 && l.onTmpfs(sub) {
		out = append(out, sub)
	}
	return out
}
