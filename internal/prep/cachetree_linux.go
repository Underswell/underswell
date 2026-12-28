//go:build linux

package prep

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// fdTree is cacheTree on a descriptor of the directory opened with O_PATH: such a descriptor needs no permission on the
// directory itself, so a directory made under a restrictive umask can be opened, changed to 0755 through it, and used.
type fdTree struct{ fd int }

// pathFlags open a directory, never a link, as a descriptor of the object itself.
const pathFlags = unix.O_PATH | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

// treeErr is the error of an open relative to a cacheTree: the sentinels for absence, a link or a file, the errno otherwise.
func treeErr(err error) error {
	switch err {
	case unix.ENOENT:
		return errAbsent
	case unix.ELOOP, unix.ENOTDIR:
		return errNotDir
	}
	return err
}

func (t fdTree) Sub(name string) (cacheTree, error) {
	fd, err := unix.Openat(t.fd, name, pathFlags, 0)
	if err != nil {
		return nil, treeErr(err)
	}
	return fdTree{fd}, nil
}

func (t fdTree) Mkdir(name string) (cacheTree, error) {
	err := unix.Mkdirat(t.fd, name, 0o755)
	if err != nil && err != unix.EEXIST {
		return nil, err
	}
	sub, serr := t.Sub(name)
	if err == nil && serr == nil {
		serr = fixFd(sub.(fdTree).fd, func(bool, os.FileMode) os.FileMode { return 0o755 })
		if serr != nil {
			sub.Close()
		}
	}
	if serr != nil {
		return nil, serr
	}
	return sub, nil
}

// fixFd changes the mode of the object a descriptor refers to, through /proc/self/fd (chmod of the descriptor's own
// object, not of a name), after checking that it is a directory or a regular file.
func fixFd(fd int, f modeFix) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return err
	}
	dir := st.Mode&unix.S_IFMT == unix.S_IFDIR
	if !dir && st.Mode&unix.S_IFMT != unix.S_IFREG {
		return errNotFile
	}
	return unix.Chmod("/proc/self/fd/"+strconv.Itoa(fd), uint32(f(dir, os.FileMode(st.Mode&0o777))))
}

func (t fdTree) Close() error { return unix.Close(t.fd) }
