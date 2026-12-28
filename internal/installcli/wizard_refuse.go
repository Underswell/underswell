package installcli

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// errReported is a command that stopped and has said why: Run only answers the exit code.
var errReported = errors.New("stopped")

// wizardInterrupted is outcome O5, before the record.
func wizardInterrupted(std IO) error {
	fmt.Fprintln(std.Stdout, "stopped: the installer stopped before a project was registered; the page cannot finish without it")
	fmt.Fprintln(std.Stdout, "next: underswell wizard (with no account yet it prints a new link; underswell down stops the wizard)")
	return errReported
}

// startWizard creates the wizard's application anew.
func startWizard(ctx context.Context, env Env, hash string, expires time.Time, refusal string) error {
	text, err := composeWizard(env.Images, hash, expires, refusal)
	if err != nil {
		return err
	}
	_, err = must(ctx, env.Runner, "start the wizard", composeCmd(text, "up", "-d", "--force-recreate", "app"))
	return err
}

// refuseRequest is outcome O1, and O1x when the wizard cannot be started again.
func refuseRequest(ctx context.Context, std IO, env Env, why error) (bool, error) {
	kind := RefusalKind(why)
	fmt.Fprintln(std.Stdout, "refused: "+kind+": "+why.Error())
	fmt.Fprintln(std.Stdout, "next: correct it in the browser and send again")
	if err := startWizard(ctx, env, "", time.Time{}, kind); err != nil {
		return true, fmt.Errorf("the wizard could not be restarted: %w; next: underswell wizard", err)
	}
	return false, nil
}
