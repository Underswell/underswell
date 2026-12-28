package prep

import (
	"errors"
	"path"
	"slices"
	"strings"
)

// dirNameOK is the one grammar of a component of a bundle directory, valid whatever the host's path rules are (the slash is the
// only separator; no colon, no backslash, nothing a file system reads as more than a name): letters, digits, dot, underscore and
// hyphen, not ending in a dot, and not a name Windows reserves for a device. Both walks read only such names, so they read every
// path alike.
func dirNameOK(c string) bool {
	if c == "" || strings.HasSuffix(c, ".") {
		return false
	}
	for _, r := range c {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	stem, _, _ := strings.Cut(strings.ToLower(c), ".")
	if slices.Contains([]string{"con", "prn", "aux", "nul"}, stem) {
		return false
	}
	return !(len(stem) == 4 && (strings.HasPrefix(stem, "com") || strings.HasPrefix(stem, "lpt")) && stem[3] >= '0' && stem[3] <= '9')
}

// CheckDirs refuses a recipe's Dirs that uw-prep must not make: an entry that is not a clean relative slash path (empty,
// absolute, with a dot, a double dot, a double or a trailing slash, or a component outside the grammar of a directory name), or, when the bundle keeps paths (Finish runs), one
// that the cache layout would remove: the path itself or any ancestor of it that Finish does not leave in place (KeepsDir).
// The empty list is fine.
func CheckDirs(dirs, keep, drop []string) error {
	r := Recipe{Keep: keep, Drop: drop}
	for _, d := range dirs {
		if d == "" || path.IsAbs(d) || path.Clean(d) != d || d == "." || d == ".." || strings.HasPrefix(d, "../") {
			return errors.New("prep: the bundle directory " + d + " is not a clean relative path")
		}
		for _, c := range strings.Split(d, "/") {
			if !dirNameOK(c) {
				return errors.New("prep: the bundle directory " + d + " has a component (" + c + ") outside the grammar of a directory name")
			}
		}
		if len(keep) == 0 {
			continue
		}
		if !r.Keeps(d) {
			return errors.New("prep: the bundle directory " + d + " is not a path the cache keeps")
		}
		parts := strings.Split(d, "/")
		for i := 1; i < len(parts); i++ {
			if a := strings.Join(parts[:i], "/"); !r.KeepsDir(a) {
				return errors.New("prep: the bundle directory " + d + " lies below " + a + ", which the cache layout removes")
			}
		}
	}
	return nil
}
