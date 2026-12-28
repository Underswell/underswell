package executor

import "time"

// On Windows the job's processes belong to an owned job object, and only the native
// Job.ProcessCleanup callback can account for them. A legacy process group id or cgroup.procs
// path cannot identify an owned Windows job, so the fallbacks below never report termination as
// confirmed. They send no signal, read no file and query no process.

// Terminate ends nothing on Windows and reports termination unconfirmed.
func Terminate(pgid int, grace time.Duration, procs string) bool {
	return false
}

// TerminateFor is Terminate for the runner role, which has no meaning on Windows.
func TerminateFor(role string, pgid int, grace time.Duration, procs string) bool {
	return false
}

// OwnCgroupProcs is empty on Windows: there is no cgroup.
func OwnCgroupProcs() string {
	return ""
}

// Confirmed reports termination unconfirmed on Windows: a cgroup.procs path is no evidence.
func Confirmed(procs string) bool {
	return false
}

// ConfirmedFor is Confirmed for the runner role, which has no meaning on Windows.
func ConfirmedFor(role, procs string) bool {
	return false
}

// Empty reports no unit empty on Windows: a cgroup.procs path is no evidence.
func Empty(procs string) bool {
	return false
}

// EmptyFor is Empty for the runner role, which has no meaning on Windows.
func EmptyFor(role, procs string) bool {
	return false
}
