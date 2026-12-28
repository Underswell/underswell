package installcli

import (
	"context"
	"fmt"
)

// down stops the application, the database and the forwarder, in that order (the composition's
// dependencies), giving each up to the 540 seconds the server needs to close. It removes nothing.
// An application without a record is stopped first and said.
func down(ctx context.Context, std IO, env Env) error {
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	found, err := stopUnrecorded(ctx, env)
	if err != nil {
		return err
	}
	inWizard := found && wizardRuns(ctx, env)
	text, err := composition(env)
	if err != nil {
		return err
	}
	if _, err := must(ctx, env.Runner, "stop", composeCmd(text, "stop", "--timeout", stopGrace)); err != nil {
		return err
	}
	fmt.Fprintln(std.Stdout, "stopped: underswell up starts it again; nothing was removed")
	if inWizard {
		fmt.Fprintln(std.Stdout, wizardStopped)
	} else if found {
		fmt.Fprintln(std.Stdout, "warn record:", unrecorded(env))
	}
	return nil
}
