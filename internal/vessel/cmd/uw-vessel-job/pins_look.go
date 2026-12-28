//go:build unix

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// lookAt looks at name inside the directory open as parent without following a link.
func lookAt(parent int, name, path string) (unix.Stat_t, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(parent, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return st, &os.PathError{Op: "fstatat", Path: path, Err: err}
	}
	return st, nil
}

// sameObject says whether two looks are at one filesystem object of one kind: device and inode.
func sameObject(a, b *unix.Stat_t) bool {
	return uint64(a.Dev) == uint64(b.Dev) && uint64(a.Ino) == uint64(b.Ino) && a.Mode&unix.S_IFMT == b.Mode&unix.S_IFMT
}
