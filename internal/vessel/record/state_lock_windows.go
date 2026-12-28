package record

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockRecord takes an exclusive lock on the first byte of the lock file and
// fails at once if another handle already holds it. Closing the file
// releases the lock.
func lockRecord(f *os.File) error {
	var ol windows.Overlapped
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &ol)
}
