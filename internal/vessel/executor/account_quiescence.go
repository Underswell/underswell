package executor

// accountProcess is one snapshot row with the process's three UIDs.
type accountProcess = struct {
	PID                    int
	Real, Effective, Saved uint32
	Zombie                 bool
}

// AccountQuiescent counts each process once if any of its three UIDs matches,
// including zombies and matches from failed or incomplete scans. The slot is
// idle only when the snapshot is complete, has no error, and has no matches.
func (Job) AccountQuiescent(uid uint32, snapshot func() ([]accountProcess, bool, error)) (idle bool, matches int, err error) {
	processes, complete, err := snapshot()
	for _, process := range processes {
		if process.Real == uid || process.Effective == uid || process.Saved == uid {
			matches++
		}
	}
	return complete && err == nil && matches == 0, matches, err
}
