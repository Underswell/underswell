//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// openStepHook is called with a path after it was looked at and before it is opened; nil in the
// helper, a check sets it to change the tree at exactly that moment.
var openStepHook func(path string)

// The flags open one name without following a link (a link makes the kernel refuse: ELOOP, or
// ENOTDIR for a directory); a file is opened without blocking so a pipe cannot hold the helper.
const (
	openDirFlags  = unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_DIRECTORY
	openFileFlags = unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK
)

// cleanAbs checks that path is absolute and already clean (no dot, no dot dot, no doubled slash).
func cleanAbs(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("%s is not a clean absolute path", path)
	}
	return nil
}

func notALink(path string) error {
	return fmt.Errorf("%s is or goes through a link, or is not a directory", path)
}

// openNoLink opens the single name inside the directory open as parent, with openat and no-follow: a
// link at that name is refused by name. path is only used to name the entry in an error.
func openNoLink(parent int, name, path string, flags int) (int, error) {
	if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
		return -1, fmt.Errorf("%s: %q is not one name", path, name)
	}
	for {
		fd, err := unix.Openat(parent, name, flags, 0)
		switch {
		case err == nil:
			return fd, nil
		case errors.Is(err, unix.EINTR):
			continue
		case errors.Is(err, unix.ELOOP), errors.Is(err, unix.ENOTDIR):
			return -1, notALink(path)
		}
		return -1, &os.PathError{Op: "openat", Path: path, Err: err}
	}
}

// openSeen opens name as it was seen (seen is the look at it) with no-follow, and the opened object
// must be the one that was seen: the open itself refuses a link, the identity check refuses a swap
// for another object.
func openSeen(parent int, name, path string, seen *unix.Stat_t, flags int) (int, error) {
	if openStepHook != nil {
		openStepHook(path)
	}
	fd, err := openNoLink(parent, name, path, flags)
	if err != nil {
		return -1, err
	}
	var after unix.Stat_t
	if err := unix.Fstat(fd, &after); err != nil || !sameObject(seen, &after) {
		unix.Close(fd)
		return -1, fmt.Errorf("%s changed while it was opened", path)
	}
	return fd, nil
}
