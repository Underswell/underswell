//go:build unix

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// hashFile is the lowercase hex SHA-256 of the bytes of a regular file. The directory is opened by
// openReal and the file is opened inside it by openat with no-follow, so a link on the way, a link as
// the file itself and anything that is not a regular file are errors, and no swap after the call began
// can lead the read elsewhere.
func hashFile(path string) (string, error) {
	if err := cleanAbs(path); err != nil {
		return "", err
	}
	dir, err := openReal(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	defer unix.Close(dir)
	return hashEntry(dir, filepath.Base(path), path)
}

// hashEntry hashes the regular file called name inside the directory open as dir: it is looked at
// (no link), opened with no-follow, and hashed only if it is still the object that was seen.
func hashEntry(dir int, name, path string) (string, error) {
	seen, err := lookAt(dir, name, path)
	if err != nil {
		return "", err
	}
	if seen.Mode&unix.S_IFMT != unix.S_IFREG {
		return "", fmt.Errorf("%s is not a regular file (a link, a directory or another kind)", path)
	}
	fd, err := openSeen(dir, name, path, &seen, openFileFlags)
	if err != nil {
		return "", err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
