package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// freshOnly ends every refusal of an installation that is not new: the wizard never replaces or adopts anything.
const freshOnly = ": the setup wizard is only for a fresh install; nothing was changed; next: underswell status, " +
	"or underswell project add [NAME] FOLDER"

// freshInstall refuses an installation that holds release state, a container other than the wizard's own and the
// database's, or a project volume. A state that cannot be read refuses.
func freshInstall(ctx context.Context, env Env) error {
	if _, open, err := LoadJournal(env.StateDir); err != nil || open {
		return errors.Join(err, errors.New("an upgrade or a rollback is open"+freshOnly))
	}
	if _, found, err := LoadRelease(env.StateDir); err != nil {
		return err
	} else if found {
		return errors.New("this installation has release state (an upgrade ran)" + freshOnly)
	}
	res, err := must(ctx, env.Runner, "list the containers", docker("ps", "--all",
		"--filter", "label=com.docker.compose.project=uwinstall", "--format", "{{.Names}}"))
	if err != nil {
		return err
	}
	for _, name := range strings.Fields(res.Stdout) {
		switch {
		case name == netContainer || name == dbContainer:
		case name != appContainer:
			return errors.New("the container " + name + " exists" + freshOnly)
		case !wizardRuns(ctx, env):
			return errors.New(unrecorded(env) + freshOnly)
		}
	}
	res, err = must(ctx, env.Runner, "list the volumes", docker("volume", "ls", "--format", "{{.Name}}"))
	if err != nil {
		return err
	}
	for _, name := range strings.Fields(res.Stdout) {
		if strings.HasPrefix(name, "uw-project-") || name == upgradesVolume {
			return fmt.Errorf("the volume %s exists%s (with the original state directory of the installation)", name, freshOnly)
		}
	}
	return nil
}

// noTasks refuses a database that holds a task: application data with no registration.
func noTasks(ctx context.Context, env Env) error {
	res, err := must(ctx, env.Runner, "count the tasks", tasksCmd())
	if err != nil {
		return err
	}
	if strings.TrimSpace(res.Stdout) != "0" {
		return errors.New("the database holds tasks, or did not answer their number" + freshOnly)
	}
	return nil
}

func tasksCmd() Cmd {
	c := accountsCmd()
	c.Args[len(c.Args)-1] = "select count(1) from uw.tasks"
	return c
}
