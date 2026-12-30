package sandbox

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// WouldTimeout and WouldOutputCap bound the reader: past either, the change was not read whole.
	WouldTimeout   = 30 * time.Second
	WouldOutputCap = 4 << 20
)

// RoleWouldRead is the role label value of the reader of what would land.
const RoleWouldRead = "would-read"

// wouldName is the reader's container name, uw-<attempt>-would.
func wouldName(attempt string) string { return "uw-" + attempt + "-would" }

// WouldArgs are the reader's arguments: the review container's, with its own name, role and script. So it has no
// network, a read-only root and candidate, no secret, and the same limits of memory and processes. It is removed when
// it ends, it ends itself at WouldTimeout, and Docker keeps no log of its stream, which can hold a secret.
func WouldArgs(s ReviewSpec, check MountChecker) ([]string, error) {
	args, err := ReviewArgs(s, check)
	if err != nil {
		return nil, err
	}
	for i, a := range args {
		switch {
		case strings.HasPrefix(a, "--name="):
			args[i] = "--name=" + wouldName(s.Attempt)
		case a == "--label=uw.role="+RoleReviewRead:
			args[i] = "--label=uw.role=" + RoleWouldRead
		case a == ReviewScript:
			args[i], args[i+1] = WouldScript, "uw-would"
		}
	}
	image := slices.Index(args, "--entrypoint=/bin/sh") + 1
	args[image-1] = "--entrypoint=/usr/bin/timeout"
	limit := strconv.Itoa(int(WouldTimeout / time.Second))
	args = slices.Insert(args, image+1, "-s", "KILL", limit, "/bin/sh")
	return slices.Insert(args, 1, "--rm", "--log-driver=none"), nil
}
