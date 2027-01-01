package installcli

import (
	"context"
	"fmt"
)

// up brings the installation to its running state and repeats safely: the preflight, the images, then for a new
// installation the volumes, the secrets, the database's roles and schema and the marker; for an installed one
// none of that. The project's application starts only when a project is registered; with none and a recorded
// console, up starts the console's page instead.
func up(ctx context.Context, std IO, env Env) error {
	if err := env.Images.Check(); err != nil {
		return err
	}
	if err := reportPreflight(std.Stdout, Preflight(ctx, env)); err != nil {
		return err
	}
	// The upgrade's lock before anything changes.
	unlock, err := holdSwitch(env)
	if err != nil {
		return err
	}
	defer unlock()
	// Read under the lock: the active project and the sessions may have changed meanwhile.
	project, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return err
	}
	look := chooseRuntimes
	if !registered { // no project: nobody serves, and the page's own checks judge its container
		look = startTable
	}
	if env.Images, err = look(ctx, std, env); err != nil {
		return err
	}
	if err := ensureImages(ctx, std, env); err != nil {
		return err
	}
	done, err := installed(ctx, env)
	if err != nil {
		return err
	}
	if !done {
		if err := prepare(ctx, env); err != nil {
			return err
		}
	}
	if !registered {
		if err := refuseForeignApp(ctx, env); err != nil {
			return err
		}
	}
	if err := startDatabase(ctx, env); err != nil {
		return err
	}
	if !done {
		if err := provision(ctx, env); err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, "installed: the database is provisioned and migrated")
	}
	upTrust(ctx, std, env)
	if !registered {
		if err := unfinishedUpgrade(env); err != nil {
			fmt.Fprintln(std.Stdout, err.Error())
			return nil
		}
	}
	if !registered && env.Images.Console != "" {
		return upPage(ctx, std, env)
	}
	if !registered {
		readyNext(ctx, std, env)
		return nil
	}
	if err := startApp(ctx, std, env, project); err != nil {
		return err
	}
	// A sign-in is all that the application of a project offers.
	switch account, _ := accountOf(ctx, env); nextStep(account, true, env.Images.Console != "") {
	case stepUnread:
		fmt.Fprintln(std.Stdout, accountUnread)
	case stepEnroll:
		fmt.Fprintln(std.Stdout, "next: underswell enroll")
	}
	return nil
}

// readyNext is up's last line with no project and no console.
func readyNext(ctx context.Context, std IO, env Env) {
	const add = "underswell project add [NAME] FOLDER"
	switch account, _ := accountOf(ctx, env); nextStep(account, false, false) {
	case stepUnread:
		fmt.Fprintln(std.Stdout, accountUnread)
	case stepEnroll:
		fmt.Fprintln(std.Stdout, "ready: next, underswell enroll, then "+add)
	default:
		fmt.Fprintln(std.Stdout, "ready: next, "+add)
	}
}
