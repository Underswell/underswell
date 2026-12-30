package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// status prints the registered project, the installation's containers, the last delivery to
// the folder, each provider's state and what to run next. It reads only, after the daemon
// rule. An application
// without a record stops it.
func status(ctx context.Context, std IO, env Env) error {
	if j, open, err := LoadJournal(env.StateDir); err != nil || open {
		if err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, "upgrade: "+j.openLine()+"; next: underswell upgrade (resume) or underswell rollback")
	}
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	project, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return err
	}
	res, err := must(ctx, env.Runner, "list the containers", docker("ps", "--all",
		"--filter", "label=com.docker.compose.project=uwinstall", "--format", "{{.Names}} {{.State}}"))
	if err != nil {
		return err
	}
	running := map[string]bool{}
	for _, line := range strings.Split(res.Stdout, newline) {
		if f := strings.Fields(line); len(f) == 2 {
			running[f[0]] = f[1] == "running"
			fmt.Fprintln(std.Stdout, "container:", f[0], f[1])
		}
	}
	wizard := !registered && wizardHolds(env)
	switch {
	case len(running) > 0:
	case wizard: // its lock refuses up
		fmt.Fprintln(std.Stdout, "containers: none")
	default:
		fmt.Fprintln(std.Stdout, "containers: none; next: underswell up")
	}
	if _, exists := running[appContainer]; exists && !registered {
		if !wizardRuns(ctx, env) {
			return errors.New(unrecorded(env))
		}
	}
	if err := providerStatus(ctx, std, env); err != nil {
		return err
	}
	diskStatus(ctx, std, env)
	if wizard {
		wizardStatus(std, env)
		return nil
	}
	if !registered {
		pageStatus(ctx, std, env, running[appContainer], running[dbContainer])
		return nil
	}
	fmt.Fprintln(std.Stdout, "project:", project.Name, project.Ref, project.BaseCommit, project.Folder)
	if running[appContainer] {
		fmt.Fprintln(std.Stdout, "console:", env.Images.consoleURL())
	} else if len(running) > 0 {
		fmt.Fprintln(std.Stdout, "console: not running; next: underswell up")
	}
	return deliveryStatus(ctx, std, env, project, running[deliverContainer])
}
