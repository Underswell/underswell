package runner

import "errors"

// entryError is what Run, Resolve and ServerLost ask before anything else, for the platform goos: the role must be
// known (roleError) and, on macOS, the accounts of the role must be sound (roleAccounts, the line the preflight shows):
// resolved, not root, distinct, the service account this process, and shared with no account of the other role. The
// start reap, the census and the quarantine look at a job account by its UID alone, so they must not run while two roles
// can share a UID: nothing is reaped, counted or moved until this passes.
func (r *Runner) entryError(goos string) error {
	if err := r.roleError(); err != nil {
		return err
	}
	if goos != "darwin" {
		return nil
	}
	if check, _, _ := r.roleAccounts(); !check.OK {
		return errors.New("runner: role accounts: " + check.Detail)
	}
	return nil
}
