//go:build darwin

package main

import (
	"bytes"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// runConfined says that the run verb applies the profile. On macOS it is a constant: there is no
// switch to turn it off.
const runConfined = true

// fdPathOf is the real path of an open descriptor (F_GETPATH). A descriptor that is no file on a
// volume (a pipe, a terminal) is an error.
func fdPathOf(fd int) (string, error) {
	buf := make([]byte, 1024)
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(unix.F_GETPATH), uintptr(unsafe.Pointer(&buf[0]))); errno != 0 {
		return "", fmt.Errorf("path of descriptor %d: %w", fd, errno)
	}
	end := bytes.IndexByte(buf, 0)
	if end <= 0 {
		return "", fmt.Errorf("descriptor %d has no path", fd)
	}
	return string(buf[:end]), nil
}
