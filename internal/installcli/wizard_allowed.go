package installcli

import (
	"context"
	"errors"
	"fmt"
)

// wizardAllowed refuses a machine the wizard is not for, each with what to run.
func wizardAllowed(ctx context.Context, env Env) error {
	if err := env.Images.Check(); err != nil {
		return err
	}
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	project, registered, err := LoadRegistration(env.StateDir)
	switch {
	case err != nil:
		return err
	case registered:
		return fmt.Errorf("the project %s (%s) is already registered: the setup wizard is for a new installation; next: underswell up", project.Name, project.Folder)
	case env.Images.Console == "":
		return errors.New("the setup wizard needs the console v2: run underswell console DIR sha256:DIGEST first")
	}
	done, err := installed(ctx, env)
	switch {
	case err != nil:
		return err
	case !done:
		return errors.New("the installation is not finished: run underswell up first")
	}
	return freshInstall(ctx, env)
}
