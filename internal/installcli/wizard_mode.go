package installcli

import (
	"context"
	"fmt"
	"strings"
)

// wizardStopped is down's second line in wizard mode.
const wizardStopped = "stopped: the setup wizard; underswell wizard starts it again"

// wizardRuns reports whether the application that exists is the setup wizard's, by its label. A reading that fails is
// not the wizard's: status and down then say unrecorded.
func wizardRuns(ctx context.Context, env Env) bool {
	q := string(rune(34))
	res, err := env.Runner.Run(ctx, docker("inspect", "--format", "{{index .Config.Labels "+q+"uw.role"+q+"}}", appContainer))
	return err == nil && res.Exit == 0 && strings.TrimSpace(res.Stdout) == "wizard"
}

// wizardURL is the wizard's page.
func (m Images) wizardURL() string { return "http://" + m.consoleAddr() + "/app/first-run" }

// wizardStoppedStatus is the rest of status while the wizard's application is stopped: no provider is asked.
func wizardStoppedStatus(std IO) error {
	fmt.Fprintln(std.Stdout, "project: none; the setup wizard is stopped")
	fmt.Fprintln(std.Stdout, "next: underswell wizard starts it again")
	return nil
}

// wizardStatus is the rest of status while the wizard runs.
func wizardStatus(ctx context.Context, std IO, env Env) error {
	if err := providerStatus(ctx, std, env); err != nil {
		return err
	}
	diskStatus(ctx, std, env)
	fmt.Fprintln(std.Stdout, "project: none; the setup wizard runs at "+env.Images.wizardURL())
	fmt.Fprintln(std.Stdout, "next: finish the cards in the browser while underswell wizard runs; with no account yet, underswell wizard prints a new link")
	return nil
}
