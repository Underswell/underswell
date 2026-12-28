//go:build !windows

package executor

import "strconv"

// StartTime is field 22 of /proc/<pid>/stat, or 0 when the process is gone.
func StartTime(pid int) uint64 {
	f := stat(pid)
	if len(f) < 20 {
		return 0
	}
	n, _ := strconv.ParseUint(f[19], 10, 64)
	return n
}
