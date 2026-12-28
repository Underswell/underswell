//go:build !windows

package executor

// stepReady reports whether steps can be launched; here they always can.
func stepReady(j *Job) error { return nil }
