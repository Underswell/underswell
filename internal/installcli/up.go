package installcli

import (
	"context"
	"fmt"
)

// up brings the installation to its running state and repeats safely: the preflight, the images,
// then for a new installation the volumes, the secrets, the database's roles and schema and the
// marker; for an installed one none of that. The application starts only when a project is
// registered.
func up(ctx context.Context, std IO, env Env) error {
	if err := env.Images.Check(); err != nil {
		return err
	}
	if err := reportPreflight(std.Stdout, Preflight(ctx, env)); err != nil {
		return err
	}
	project, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return err
	}
	// The upgrade's lock before anything changes.
	unlock, err := holdSwitch(env)
	if err != nil {
		return err
	}
	defer unlock()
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
		fmt.Fprintln(std.Stdout, "ready: next, underswell enroll, then underswell project add [NAME] FOLDER")
		upWizard(ctx, std, env)
		return nil
	}
	// Read again under the lock: the active project may have changed meanwhile.
	if project, _, err = LoadRegistration(env.StateDir); err != nil {
		return err
	}
	return startApp(ctx, std, env, project)
}
