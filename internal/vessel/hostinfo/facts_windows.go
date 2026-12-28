//go:build windows

// Package hostinfo reports the host facts a runner sends in its hello: the kernel release and the
// bytes available to the caller on the volume of a directory.
package hostinfo

import (
	"fmt"
	"math"

	"golang.org/x/sys/windows"
)

// Kernel returns major.minor.build from RtlGetVersion, which is not subject to the manifest-based
// version lie of GetVersionEx.
func Kernel() string {
	v := windows.RtlGetVersion()
	return formatKernel(v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

func formatKernel(major, minor, build uint32) string {
	return fmt.Sprintf("%d.%d.%d", major, minor, build)
}

// AvailableBytes returns the free bytes available to the calling user (quotas applied) on the
// volume holding dir, from GetDiskFreeSpaceEx. On error it returns 0 and the error.
func AvailableBytes(dir string) (int64, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var caller uint64
	if err := windows.GetDiskFreeSpaceEx(p, &caller, nil, nil); err != nil {
		return 0, fmt.Errorf("hostinfo: free space of %s: %w", dir, err)
	}
	return checkedBytes(caller)
}

// checkedBytes converts a byte count to int64, rejecting values that do not fit.
func checkedBytes(n uint64) (int64, error) {
	if n > math.MaxInt64 {
		return 0, fmt.Errorf("hostinfo: byte count %d overflows int64", n)
	}
	return int64(n), nil
}
