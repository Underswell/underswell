package runner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"underswell/internal/vessel/wire"
)

// prepareAssignedWorkspace hands the job-owned work directory of id to the run and
// opens only the search grant on its execution directory. A missing work is staged
// and renamed into place; an existing one is checked without changing it. Any open
// or verification failure is joined with revocation. Only Darwin uses ACL grants.
func (r *Runner) prepareAssignedWorkspace(id string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	if !wire.IsUUID(id) {
		return errors.New("runner: refusing to prepare the workspace of a malformed execution id")
	}
	dir := r.Cfg.ExecDir(id)
	incoming := filepath.Join(r.Cfg.DataRoot, "incoming")
	work := filepath.Join(dir, "work")
	if err := errors.Join(
		r.revokeWorkspaceSearch(dir, workspaceACLCommand),
		r.revokeWorkspaceSearch(filepath.Join(r.Cfg.DataRoot, "setup"), workspaceACLCommand),
		r.revokeIncomingGrant(incoming, workspaceACLCommand)); err != nil {
		return err
	}
	uid, err := r.jobWorkspaceUID()
	if err != nil {
		return err
	}
	_, err = os.Lstat(work)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		var stage string
		if stage, err = r.stageJobDirectory(id); err == nil {
			if _, e := os.Lstat(work); !errors.Is(e, fs.ErrNotExist) {
				err = errors.New("runner: the job workspace collides with an existing entry")
			} else {
				err = os.Rename(stage, work)
			}
		}
	case err != nil:
		err = fmt.Errorf("runner: cannot inspect the job workspace: %w", err)
	}
	if err == nil {
		err = emptyIncoming(incoming)
	}
	if err == nil {
		err = r.checkJobWorkspace(work, uid, workspaceACLCommand)
	}
	if err != nil {
		return err
	}
	return r.openAssignedSearch(dir, workspaceACLCommand)
}

// openAssignedSearch opens the role's search grant on dir with the given ACL tool runner and reads it back.
func (r *Runner) openAssignedSearch(dir string, command func(string, ...string) ([]byte, error)) error {
	a, err := r.aces()
	if err != nil {
		return err
	}
	_, err = command("/bin/chmod", "+a", a.search, dir)
	if err == nil {
		var out []byte
		out, err = command("/bin/ls", "-lde", dir)
		if err == nil && a.workspaceClass(string(out)) != workspaceACLOpen {
			err = errors.New("runner: the workspace search grant did not open as expected")
		}
	}
	if err != nil {
		return errors.Join(err, r.revokeWorkspaceSearch(dir, command))
	}
	return nil
}

// emptyIncoming refuses any entry left in the incoming directory.
func emptyIncoming(incoming string) error {
	entries, err := os.ReadDir(incoming)
	if err != nil {
		return fmt.Errorf("runner: cannot read the incoming directory: %w", err)
	}
	if len(entries) != 0 {
		return errors.New("runner: the incoming directory holds unexpected entries")
	}
	return nil
}
