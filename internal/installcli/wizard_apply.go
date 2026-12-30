package installcli

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/wizard"
)

// applyRequest registers one request. end false: it was refused, the wizard says so in the browser and waits for
// another.
func applyRequest(ctx context.Context, std IO, env Env, request wizard.Request) (end bool, err error) {
	unlock, err := holdSwitch(env)
	if err != nil {
		return refuseRequest(ctx, std, env, err)
	}
	defer unlock()
	project, err := registerProject(ctx, std, env, request.Name, request.Folder)
	switch {
	case err != nil && ctx.Err() != nil:
		return true, wizardInterrupted(std)
	case err != nil:
		return refuseRequest(ctx, std, env, err)
	}
	// Read again under the lock: a login made while the wizard ran counts.
	if env.Images, err = withSessions(env.Images, env.StateDir); err == nil {
		err = startDatabase(ctx, env)
	}
	if err == nil {
		err = startApp(ctx, std, env, project)
	}
	var undelivered deliveryError
	switch {
	case err == nil:
		fmt.Fprintln(std.Stdout, "wizard: done; the console is at http://"+env.Images.consoleAddr()+"/app/")
		return true, nil
	case errors.As(err, &undelivered):
		return true, err
	}
	return true, fmt.Errorf("%w"+newline+"next: underswell up", err)
}
