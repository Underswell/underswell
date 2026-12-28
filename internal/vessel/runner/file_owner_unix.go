//go:build !windows

package runner

import (
	"io/fs"
	"syscall"
)

// fileOwner returns the owner UID and the device of a file's Unix stat. The Darwin workspace
// checks compare them with the service and job accounts and the data root's device.
func fileOwner(fi fs.FileInfo) (uid uint32, dev uint64, ok bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	return st.Uid, uint64(st.Dev), true
}
