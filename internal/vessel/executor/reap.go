//go:build !windows

package executor

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

var becomeSubreaper = func() error {
	return errors.New("child subreaper is unsupported on this platform")
}

// BecomeSubreaper makes this process the reaper of every orphaned descendant, so a job's
// background process stays under the runner and is ended by the termination.
// It returns an error on platforms without subreaper support.
func BecomeSubreaper() error { return becomeSubreaper() }

// reapOrphans reaps every zombie child of this process except skip, the step's direct child,
// which its own wait (through its pidfd) reaps; so the two waits never race.
func reapOrphans(skip int) {
	for _, p := range children(os.Getpid()) {
		if p == skip || !zombie(p) {
			continue
		}
		unix.Wait4(p, nil, unix.WNOHANG, nil)
	}
}

// reaper runs reapOrphans until stop is closed.
func reaper(skip int, stop <-chan struct{}) {
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			reapOrphans(skip)
		}
	}
}

// live lists the descendants that have not exited.
func live() []int {
	var out []int
	for _, p := range descendants() {
		if !zombie(p) {
			out = append(out, p)
		}
	}
	return out
}
