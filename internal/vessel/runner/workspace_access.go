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

// workspaceSearchACE is the general role's entry: the only one the runner ever grants on an execution
// workspace, and so the only one it will remove (roleACEs names it for the role).
const workspaceSearchACE = "user:uwjob" + searchRights

const listingEOL = string(rune(10))

type workspaceACL int

const (
	workspaceACLUnexpected workspaceACL = iota
	workspaceACLClosed
	workspaceACLOpen
)

// closeExecutionWorkspace revokes the job user's grants on the workspace of id and on
// the setup and incoming roots, and verifies each is closed again. Every closure is
// attempted and the failures are joined. Both roots absent is accepted; a single
// missing root is an error. Only Darwin uses ACL grants.
func (r *Runner) closeExecutionWorkspace(id string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	if !wire.IsUUID(id) {
		return errors.New("runner: refusing to close the workspace of a malformed execution id")
	}
	errs := []error{r.revokeWorkspaceSearch(r.Cfg.ExecDir(id), workspaceACLCommand)}
	setup := filepath.Join(r.Cfg.DataRoot, "setup")
	incoming := filepath.Join(r.Cfg.DataRoot, "incoming")
	_, setupErr := os.Lstat(setup)
	_, incomingErr := os.Lstat(incoming)
	if !errors.Is(setupErr, fs.ErrNotExist) || !errors.Is(incomingErr, fs.ErrNotExist) {
		errs = append(errs,
			r.revokeWorkspaceSearch(setup, workspaceACLCommand),
			r.revokeIncomingGrant(incoming, workspaceACLCommand))
	}
	return errors.Join(errs...)
}

// revokeWorkspaceSearch removes workspaceSearchACE from dir when present and verifies
// the listing then shows a private directory with no ACL. Any other state is an error.
func (r *Runner) revokeWorkspaceSearch(dir string, command func(string, ...string) ([]byte, error)) error {
	a, err := r.aces()
	if err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("runner: cannot inspect the workspace: %w", err)
	}
	uid, _, ok := fileOwner(fi)
	if !ok || fi.Mode() != fs.ModeDir|0o700 || int(uid) != os.Geteuid() {
		return errors.New("runner: the workspace is not a private directory owned by the runner")
	}
	for pass := 0; ; pass++ {
		out, err := command("/bin/ls", "-lde", dir)
		if err != nil {
			return fmt.Errorf("runner: cannot list the workspace ACL: %w", err)
		}
		switch a.workspaceClass(string(out)) {
		case workspaceACLClosed:
			return nil
		case workspaceACLOpen:
			if pass != 0 {
				return errors.New("runner: the workspace search grant survived revocation")
			}
			if _, err := command("/bin/chmod", "-a", a.search, dir); err != nil {
				return fmt.Errorf("runner: cannot revoke the workspace search grant: %w", err)
			}
		default:
			return errors.New("runner: unexpected workspace ACL listing")
		}
	}
}
