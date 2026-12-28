//go:build !windows

package record

import (
	"os"

	"golang.org/x/sys/unix"
)

// lockRecord takes an exclusive, non-blocking flock on the lock file.
func lockRecord(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}
