//go:build unix

package main

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// openReal opens the directory at dir without trusting its pathname after the call: the walk starts at
// the root and takes one name at a time, each looked at (no link) and opened with openat and no-follow
// relative to the directory opened before it, and each opened directory must be the very directory that
// was looked at. A link at any name, before or during the walk, is an error naming that name. What
// this returns is the open directory that was really reached; the caller closes it. dir must be
// absolute and clean.
func openReal(dir string) (int, error) {
	if err := cleanAbs(dir); err != nil {
		return -1, err
	}
	cur, err := unix.Open("/", unix.O_RDONLY|unix.O_CLOEXEC|unix.O_DIRECTORY, 0)
	if err != nil {
		return -1, err
	}
	walked := "/"
	for _, name := range strings.Split(dir, "/") {
		if name == "" {
			continue
		}
		walked = filepath.Join(walked, name)
		next, err := openStep(cur, walked, name)
		unix.Close(cur)
		if err != nil {
			return -1, err
		}
		cur = next
	}
	return cur, nil
}

// openStep opens the directory called name inside parent: it is looked at without following a link,
// then opened with no-follow, and the opened directory must be the one that was looked at.
func openStep(parent int, path, name string) (int, error) {
	seen, err := lookAt(parent, name, path)
	if err != nil {
		return -1, err
	}
	if seen.Mode&unix.S_IFMT != unix.S_IFDIR {
		return -1, notALink(path)
	}
	return openSeen(parent, name, path, &seen, openDirFlags)
}
