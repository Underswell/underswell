//go:build darwin && !ios

package main

import (
	"fmt"
	"io"

	"golang.org/x/sys/unix"

	"underswell/internal/vessel/runner"
)

// installVolumePath is the only volume the installer may write to.
const installVolumePath = "/Volumes/uw-vessel"

func init() {
	commands["check-install-volume"] = cmdCheckInstallVolume
}

// check-install-volume is a read-only gate: it exits 0 silently only when
// installVolumePath is the pinned APFS volume with the expected VolumeUUID and
// ownership is honored. Every failure exits 1 with a generic diagnostic that
// never echoes arguments or underlying errors.
func cmdCheckInstallVolume(args []string, out, errOut io.Writer) int {
	refuse := func() int {
		fmt.Fprintln(errOut, "uw-vessel: install volume gate refused; expected one pinned APFS volume UUID at the fixed install path")
		return 1
	}
	if len(args) != 1 || args[0] == "" {
		return refuse()
	}
	var stat unix.Statfs_t
	if err := unix.Statfs(installVolumePath, &stat); err != nil {
		return refuse()
	}
	if stat.Flags&unix.MNT_IGNORE_OWNERSHIP != 0 {
		return refuse()
	}
	if err := runner.CheckMount("", runner.Mount{Path: installVolumePath, Source: args[0], FSType: "apfs"}); err != nil {
		return refuse()
	}
	return 0
}
