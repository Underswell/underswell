package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// lookOnPath finds a program on the PATH of this process. It is the lookup behind pinHost.lookPath.
func lookOnPath(name string) (string, error) {
	return lookIn(os.Getenv("PATH"), name)
}

// lookIn finds name in the directories of a PATH list, in order, judging every directory exactly as
// it was written: the standard library lookup joins the directory and the name and so cleans the
// path before anyone can look at the entry, which would let a PATH entry that is not canonical
// (an empty entry, a relative one, a dot or dot dot step, a doubled slash) stand for another
// directory. An entry that is not canonical is an error naming it, but only when the search
// reaches it: the entries after the first program found are never judged. One trailing slash is
// allowed (it names the same directory), as for SDKROOT.
func lookIn(list, name string) (string, error) {
	for _, entry := range strings.Split(list, ":") {
		dir, err := pathEntry(entry)
		if err != nil {
			return "", err
		}
		found := filepath.Join(dir, name)
		if info, err := os.Stat(found); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return found, nil
		}
	}
	return "", errors.New(name + " is not in a directory of PATH")
}

// pathEntry returns the directory a PATH entry names, or an error naming the entry as it was given.
func pathEntry(entry string) (string, error) {
	if entry == "" {
		return "", errors.New("PATH has an empty entry (it would mean the current directory)")
	}
	if !filepath.IsAbs(entry) {
		return "", fmt.Errorf("PATH entry %q is not an absolute path", entry)
	}
	dir, slash := entry, len(entry) > 1 && strings.HasSuffix(entry, "/")
	if slash {
		dir = strings.TrimSuffix(entry, "/")
	}
	if filepath.Clean(dir) != dir || (slash && dir == "/") {
		return "", fmt.Errorf("PATH entry %q is not a canonical path (it cleans to %s)", entry, filepath.Clean(dir))
	}
	return dir, nil
}
