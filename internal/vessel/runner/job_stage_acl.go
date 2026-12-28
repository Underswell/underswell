package runner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"strconv"

	"underswell/internal/vessel/executor"
)

// validJobUID reports whether job is a usable job account UID: not root and distinct
// from both the real and effective service UIDs.
func (r *Runner) validJobUID(job, real, effective uint32) bool {
	return job != 0 && job != real && job != effective
}

// jobWorkspaceUID resolves the installed job account of the role and validates its UID.
func (r *Runner) jobWorkspaceUID() (uint32, error) { return r.jobAccountUID(user.Lookup) }

// jobAccountUID is jobWorkspaceUID with the account lookup given, so a check can answer for any account.
func (r *Runner) jobAccountUID(lookup func(string) (*user.User, error)) (uint32, error) {
	pair, err := executor.PairForRole(r.Cfg.Role)
	if err != nil {
		return 0, err
	}
	u, err := lookup(pair.Job)
	if err != nil {
		return 0, fmt.Errorf("runner: cannot resolve the job account: %w", err)
	}
	id, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("runner: malformed job account UID: %w", err)
	}
	job := uint32(id)
	if !r.validJobUID(job, uint32(os.Getuid()), uint32(os.Geteuid())) {
		return 0, errors.New("runner: the job account UID is root or the service UID")
	}
	return job, nil
}

// checkJobWorkspace verifies dir is a private directory owned by uid on the DataRoot
// device whose ACL holds only the inherited service collection entry.
func (r *Runner) checkJobWorkspace(dir string, uid uint32, command func(string, ...string) ([]byte, error)) error {
	a, err := r.aces()
	if err != nil {
		return err
	}
	ri, err := os.Lstat(r.Cfg.DataRoot)
	if err != nil {
		return fmt.Errorf("runner: cannot inspect the data root: %w", err)
	}
	_, rootDev, ok := fileOwner(ri)
	if !ok || !ri.Mode().IsDir() {
		return errors.New("runner: the data root is not a directory")
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("runner: cannot inspect the job workspace: %w", err)
	}
	workUID, workDev, ok := fileOwner(fi)
	if !ok || fi.Mode() != fs.ModeDir|0o700 || workUID != uid || workDev != rootDev {
		return errors.New("runner: the job workspace is not a private directory of the job account")
	}
	out, err := command("/bin/ls", "-lde", dir)
	if err != nil {
		return fmt.Errorf("runner: cannot list the job workspace ACL: %w", err)
	}
	if !a.collectionOnly(string(out)) {
		return errors.New("runner: unexpected job workspace ACL listing")
	}
	return nil
}
