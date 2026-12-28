package executor

import "golang.org/x/sys/unix"

func init() {
	becomeSubreaper = func() error {
		return unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0)
	}
}
