//go:build unix

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"golang.org/x/sys/unix"
)

// treeFile is a regular file found in a tree: its path below the root, with slashes, and its sha256.
type treeFile struct {
	rel string
	sum string
}

// hashTree is the SHA-256 of the manifest of a directory tree: the lines "sha256 path" of every
// regular file (path below the root, with slashes), sorted by that path as a whole, each line ending
// in one LF. Links and other kinds are neither listed nor followed. The root is opened by openReal and
// every name below it with openat and no-follow relative to its own directory. A file or directory
// that cannot be read, or a tree with no regular file, is an error: evidence is never skipped.
func hashTree(root string) (string, error) {
	dir, err := openReal(root)
	if err != nil {
		return "", err
	}
	defer unix.Close(dir)
	var files []treeFile
	if err := walkTree(dir, root, "", &files); err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New(root + " holds no regular file")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%s %s%c", f.sum, f.rel, 10)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// walkTree hashes the regular files of the directory open as dir and of the directories below it.
func walkTree(dir int, path, rel string, files *[]treeFile) error {
	names, err := listNames(dir, path)
	if err != nil {
		return err
	}
	for _, name := range names {
		child, crel := filepath.Join(path, name), name
		if rel != "" {
			crel = rel + "/" + name
		}
		seen, err := lookAt(dir, name, child)
		if err != nil {
			return err
		}
		switch seen.Mode & unix.S_IFMT {
		case unix.S_IFDIR:
			sub, err := openSeen(dir, name, child, &seen, openDirFlags)
			if err == nil {
				err = walkTree(sub, child, crel, files)
				unix.Close(sub)
			}
			if err != nil {
				return err
			}
		case unix.S_IFREG:
			sum, err := hashEntry(dir, name, child)
			if err != nil {
				return err
			}
			*files = append(*files, treeFile{crel, sum})
		}
	}
	return nil
}

// listNames reads the names of the directory open as dir (a duplicate of it is read, dir stays usable).
func listNames(dir int, path string) ([]string, error) {
	dup, err := unix.FcntlInt(uintptr(dir), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "dup", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(dup), path)
	defer f.Close()
	return f.Readdirnames(-1)
}
