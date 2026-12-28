package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// withStagingGrants opens the job user's grants on the setup and incoming roots,
// runs action once with both verified open, and always revokes both afterwards.
// The action outcome is joined with every revocation failure. Other ACL entries
// are left in place.
func (r *Runner) withStagingGrants(command func(string, ...string) ([]byte, error), action func() error) (err error) {
	a, err := r.aces()
	if err != nil {
		return err
	}
	setup := filepath.Join(r.Cfg.DataRoot, "setup")
	incoming := filepath.Join(r.Cfg.DataRoot, "incoming")
	for _, dir := range []string{setup, incoming} {
		fi, err := os.Lstat(dir)
		if err != nil {
			return fmt.Errorf("runner: cannot inspect a staging directory: %w", err)
		}
		if !isPrivateStagingDirectory(fi) {
			return errors.New("runner: a staging directory is not a private directory owned by the runner")
		}
	}
	type grant struct {
		dir, ace string
		classify func(string) workspaceACL
	}
	grants := []grant{
		{setup, a.search, a.workspaceClass},
		{incoming, a.grant, a.incomingClass},
	}
	for _, g := range grants {
		out, err := command("/bin/ls", "-lde", g.dir)
		if err != nil {
			return fmt.Errorf("runner: cannot list a staging ACL: %w", err)
		}
		if g.classify(string(out)) != workspaceACLClosed {
			return errors.New("runner: a staging directory is not closed before granting")
		}
	}
	defer func() {
		err = errors.Join(err,
			r.revokeWorkspaceSearch(setup, command),
			r.revokeIncomingGrant(incoming, command))
	}()
	for _, g := range grants {
		if _, err := command("/bin/chmod", "+a", g.ace, g.dir); err != nil {
			return fmt.Errorf("runner: cannot open a staging grant: %w", err)
		}
		out, err := command("/bin/ls", "-lde", g.dir)
		if err != nil {
			return fmt.Errorf("runner: cannot list a staging ACL: %w", err)
		}
		if g.classify(string(out)) != workspaceACLOpen {
			return errors.New("runner: a staging grant did not open as expected")
		}
	}
	return action()
}
