//go:build !windows

package executor

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Terminate ends the job and reports whether cleanup is confirmed. On Darwin it reaps the job
// account through the installed helper. On Linux it sends SIGTERM to the process group (if pgid
// is positive) and every descendant, waits up to grace, then sends SIGKILL if needed. Linux
// confirmation requires no live descendants and only this process in procs, which defaults to
// the service's own cgroup.procs.
func Terminate(pgid int, grace time.Duration, procs string) bool {
	return TerminateFor("", pgid, grace, procs)
}

// TerminateFor is Terminate for the runner role: on Darwin it reaps the role's job account.
func TerminateFor(role string, pgid int, grace time.Duration, procs string) bool {
	if runtime.GOOS == "darwin" {
		return terminateJobAccount(role, grace)
	}
	signal(pgid, unix.SIGTERM)
	if !gone(grace) {
		signal(pgid, unix.SIGKILL)
		gone(5 * time.Second)
	}
	reapOrphans(0)
	return len(live()) == 0 && onlySelf(procs)
}

func signal(pgid int, sig unix.Signal) {
	if pgid > 0 {
		unix.Kill(-pgid, sig)
	}
	for _, p := range live() {
		unix.Kill(p, sig)
	}
}

func gone(wait time.Duration) bool {
	end := time.Now().Add(wait)
	for {
		reapOrphans(0)
		if len(live()) == 0 {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// onlySelf reports whether the cgroup.procs file lists this process alone.
func onlySelf(procs string) bool {
	if procs == "" {
		procs = OwnCgroupProcs()
	}
	b, err := os.ReadFile(procs)
	if err != nil {
		return false
	}
	ownPID := strconv.Itoa(os.Getpid())
	for _, f := range strings.Fields(string(b)) {
		if f != ownPID {
			return false
		}
	}
	return true
}

// OwnCgroupProcs is the cgroup.procs file of this process's cgroup (cgroup v2), from /proc/self/cgroup.
func OwnCgroupProcs() string {
	b, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(b), string(rune(10))) {
		if p, ok := strings.CutPrefix(l, "0::"); ok {
			return "/sys/fs/cgroup" + strings.TrimSuffix(p, "/") + "/cgroup.procs"
		}
	}
	return ""
}

// Confirmed observes whether the job account is empty on Darwin. On Linux it checks that no
// descendant runs and that procs, which defaults to the service's cgroup.procs, lists only this process.
func Confirmed(procs string) bool { return ConfirmedFor("", procs) }

// ConfirmedFor is Confirmed for the runner role: on Darwin it observes the role's job account.
func ConfirmedFor(role, procs string) bool {
	if runtime.GOOS == "darwin" {
		return jobAccountEmpty(role)
	}
	reapOrphans(0)
	return len(live()) == 0 && onlySelf(procs)
}

// Empty observes whether the job account is empty on Darwin. On Linux it reports whether the
// cgroup.procs file of another unit is absent or lists no process.
func Empty(procs string) bool { return EmptyFor("", procs) }

// EmptyFor is Empty for the runner role: on Darwin it observes the role's job account.
func EmptyFor(role, procs string) bool {
	if runtime.GOOS == "darwin" {
		return jobAccountEmpty(role)
	}
	b, err := os.ReadFile(procs)
	return os.IsNotExist(err) || (err == nil && len(strings.Fields(string(b))) == 0)
}
