//go:build darwin

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

// On macOS the helper has the verb pins, and the usage names it.
var pinsVerbOn = true

const pinsUsage = " | pins"

// realPinOps are the native operations of the probes. Each returns the error of the operation itself,
// and undoes what it created.
func realPinOps() pinOps {
	return pinOps{
		dial: func(network, addr string) error {
			c, err := net.DialTimeout(network, addr, 3*time.Second)
			if err != nil {
				return err
			}
			defer c.Close()
			if network == "udp" {
				_, err = c.Write([]byte{0})
			}
			return err
		},
		open: func(path string) error {
			f, err := os.Open(path)
			if err == nil {
				err = f.Close()
			}
			return err
		},
		create: func(dir string) error {
			name := filepath.Join(dir, fmt.Sprintf("uw-pins-probe-%d", os.Getpid()))
			f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err == nil {
				err = f.Close()
				os.Remove(name)
			}
			return err
		},
		shm: func(prefix string) error {
			name, err := syscall.BytePtrFromString(fmt.Sprintf("%s-%d", prefix, os.Getpid()))
			if err != nil {
				return err
			}
			fd, _, errno := syscall.Syscall(syscall.SYS_SHM_OPEN, uintptr(unsafe.Pointer(name)), uintptr(syscall.O_CREAT|syscall.O_EXCL|syscall.O_RDWR), 0o600)
			if errno != 0 {
				return errno
			}
			syscall.Close(int(fd))
			syscall.Syscall(syscall.SYS_SHM_UNLINK, uintptr(unsafe.Pointer(name)), 0, 0)
			return nil
		},
		lookup: net.LookupHost,
	}
}
