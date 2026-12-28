package installcli

import (
	"fmt"
	"slices"
	"strings"
)

// removeApply removes, on a resume of the migration, the apply container a cut run of this upgrade may
// have left, before anything is read: its open step is one transaction, so it is rolled back.
func (u *upgradeRun) removeApply() error {
	if !u.reapply {
		return nil
	}
	name := applyContainer + u.id
	res, err := must(u.ctx, u.env.Runner, "remove "+name, docker("rm", "--force", name))
	if err == nil || res.Exit == 1 && saysAbsent("container", res.Stderr) {
		return nil
	}
	return fmt.Errorf("%w; this run migrated nothing", err)
}

// oldStopped refuses while an old container runs; an absent one does not.
func (u *upgradeRun) oldStopped() error {
	for _, name := range []string{appContainer, deliverContainer} {
		res, err := must(u.ctx, u.env.Runner, "inspect "+name, docker("container", "inspect", "--format", "{{.State.Status}}", name))
		if res.Exit == 1 && saysAbsent("container", res.Stderr) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%w; this run migrated nothing", err)
		}
		if s := strings.TrimSpace(res.Stdout); !slices.Contains([]string{"exited", "created", "dead"}, s) {
			return fmt.Errorf("the container %s is %q, not stopped: this run migrated nothing", name, s)
		}
	}
	return nil
}
