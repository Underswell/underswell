//go:build !windows

// Package hostinfo reports the host facts a runner sends in its hello: the kernel release and the
// bytes available to the caller on the volume of a directory.
package hostinfo

import "golang.org/x/sys/unix"

// Kernel returns the uname release, or "" when uname fails.
func Kernel() string {
	var u unix.Utsname
	if err := unix.Uname(&u); err != nil {
		return ""
	}
	return unix.ByteSliceToString(u.Release[:])
}

// AvailableBytes returns the bytes available to unprivileged callers (Bavail*Bsize) on the
// filesystem holding dir. On error it returns 0 and the error.
func AvailableBytes(dir string) (int64, error) {
	var fs unix.Statfs_t
	if err := unix.Statfs(dir, &fs); err != nil {
		return 0, err
	}
	return int64(fs.Bavail) * int64(fs.Bsize), nil
}
