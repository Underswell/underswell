package installcli

import (
	"context"
	"strings"
)

// wizardStopped is down's second line with no project.
const wizardStopped = "stopped: the console's page too; underswell up starts it again"

// wizardRuns reports whether the application that exists is the one with no project (the console's page and the setup
// wizard), by its label. A reading that fails is
// not the wizard's: status and down then say unrecorded.
func wizardRuns(ctx context.Context, env Env) bool {
	return roleIsWizard(ctx, env, appContainer)
}

// roleIsWizard reads the label of the container that ref names, by name or by ID.
func roleIsWizard(ctx context.Context, env Env, ref string) bool {
	q := string(rune(34))
	res, err := env.Runner.Run(ctx, docker("inspect", "--format", "{{index .Config.Labels "+q+"uw.role"+q+"}}", ref))
	return err == nil && res.Exit == 0 && strings.TrimSpace(res.Stdout) == "wizard"
}
