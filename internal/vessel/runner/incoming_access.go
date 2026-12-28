package runner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
)

// incomingGrantACE is the general role's grant on the incoming directory, the only entry
// the runner removes there (roleACEs names it for the role).
const incomingGrantACE = "user:uwjob" + grantRights

// incomingServiceACE is the general role's collection entry, which must survive.
const incomingServiceACE = "user:uwvessel" + serviceRights

// workspaceACLCommand runs an ACL tool with an empty environment.
func workspaceACLCommand(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = []string{}
	return cmd.Output()
}

// revokeIncomingGrant removes incomingGrantACE from dir when present and verifies the
// listing then shows only the service collection entry. Any other state is an error.
func (r *Runner) revokeIncomingGrant(dir string, command func(string, ...string) ([]byte, error)) error {
	a, err := r.aces()
	if err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("runner: cannot inspect the incoming directory: %w", err)
	}
	uid, _, ok := fileOwner(fi)
	if !ok || fi.Mode() != fs.ModeDir|0o700 || int(uid) != os.Geteuid() {
		return errors.New("runner: the incoming directory is not a private directory owned by the runner")
	}
	for pass := 0; ; pass++ {
		out, err := command("/bin/ls", "-lde", dir)
		if err != nil {
			return fmt.Errorf("runner: cannot list the incoming ACL: %w", err)
		}
		switch a.incomingClass(string(out)) {
		case workspaceACLClosed:
			return nil
		case workspaceACLOpen:
			if pass != 0 {
				return errors.New("runner: the incoming grant survived revocation")
			}
			if _, err := command("/bin/chmod", "-a", a.grant, dir); err != nil {
				return fmt.Errorf("runner: cannot revoke the incoming grant: %w", err)
			}
		default:
			return errors.New("runner: unexpected incoming ACL listing")
		}
	}
}
