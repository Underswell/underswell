package winjob

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/windows"
)

// ErrCleanupTimeout reports processes still active when the limit expired.
var ErrCleanupTimeout = errors.New("winjob: cleanup timed out")

// cleanupExitCode is the exit code given to processes ended by Cleanup.
const cleanupExitCode = 1

// cleanupPoll is the longest wait between accounting queries.
const cleanupPoll = 10 * time.Millisecond

// Cleanup terminates every process in this job and waits up to limit for
// complete accounting to report zero active processes. Only a confirmed
// zero is success. On timeout it returns the last active count and an error
// wrapping ErrCleanupTimeout. The job handle stays open in every case.
func (j *Job) Cleanup(limit time.Duration) (uint32, error) {
	deadline := time.Now().Add(limit)

	if err := j.terminate(); err != nil {
		return 0, err
	}

	for {
		n, err := j.Active()
		if err != nil {
			return n, err
		}
		if n == 0 {
			return 0, nil
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return n, fmt.Errorf("%w: %d active after %v", ErrCleanupTimeout, n, limit)
		}
		time.Sleep(min(cleanupPoll, remaining))
	}
}

func (j *Job) terminate() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.h == 0 {
		return ErrClosed
	}
	return windows.TerminateJobObject(j.h, cleanupExitCode)
}
