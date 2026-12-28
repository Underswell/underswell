package installcli

import (
	"context"
	"fmt"
)

// deliverService is the composition's delivery watch.
const deliverService = "deliver"

// deliveryError is startApp's last step failing: the application runs, but nothing is delivered to the folder.
type deliveryError struct {
	folder string
	cause  error
}

func (e deliveryError) Error() string {
	return fmt.Sprintf("the application runs, but nothing is delivered to %s: %v; when the folder is back, run underswell up", e.folder, e.cause)
}

func (e deliveryError) Unwrap() error { return e.cause }

// startApp starts the application with the registered project's flags and prints the console's
// address, then starts the delivery watch anew, so that it mounts the folder as it is now (a
// folder that was removed and made again is another directory). The database is already
// accepting connections, and its version must be the release's schema (step 0). A watch that does
// not start leaves the application running.
func startApp(ctx context.Context, std IO, env Env, project Registration) error {
	if err := checkSchema(ctx, env); err != nil {
		return err
	}
	if err := ensureMachinesVolume(ctx, env); err != nil {
		return err
	}
	text, err := Compose(env.Images, env.Socket, &project)
	if err != nil {
		return err
	}
	if _, err := must(ctx, env.Runner, "start the application", composeCmd(text, "up", "-d", "app")); err != nil {
		return err
	}
	fmt.Fprintln(std.Stdout, "running: project", project.Name, "at", env.Images.consoleURL())
	fmt.Fprintln(std.Stdout, "from another machine:", tunnel(env), "then open the same address there")
	if _, err := must(ctx, env.Runner, "start the delivery", composeCmd(text, "up", "-d", "--force-recreate", deliverService)); err != nil {
		return deliveryError{project.Folder, err}
	}
	fmt.Fprintln(std.Stdout, "delivering: landed commits of", project.Ref, "go to", project.Folder, "by themselves; underswell status shows the last one")
	return nil
}

// composition is the installation's composition as it stands: with the application when a
// project is registered.
func composition(env Env) (string, error) {
	project, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return "", err
	}
	if !registered {
		return Compose(env.Images, env.Socket, nil)
	}
	return Compose(env.Images, env.Socket, &project)
}
