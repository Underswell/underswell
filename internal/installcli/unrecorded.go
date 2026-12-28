package installcli

import (
	"context"
	"strings"
)

// The registration record follows XDG_STATE_HOME, so a call with another one finds no record
// while the application of an earlier project add exists (lane A proof, observation O4).
// status and down do not take that for "no project": they say unrecorded.

// unrecorded is what they say.
func unrecorded(env Env) string {
	return "the application " + appContainer + " exists but " + env.StateDir + " holds no registration record: " +
		"run underswell with the XDG_STATE_HOME that project add ran with (unset means .local/state of the home)"
}

// stopUnrecorded is the first step of down. With no record the composition has no application,
// and a compose stop would leave one that exists running: it is then stopped by its name, with
// the same long wait. It reports whether it found one.
func stopUnrecorded(ctx context.Context, env Env) (bool, error) {
	_, registered, err := LoadRegistration(env.StateDir)
	if err != nil || registered {
		return false, err
	}
	res, err := must(ctx, env.Runner, "look for the application",
		docker("ps", "--all", "--filter", "name=^"+appContainer+"$", "--format", "{{.Names}}"))
	if err != nil || strings.TrimSpace(res.Stdout) != appContainer {
		return false, err
	}
	_, err = must(ctx, env.Runner, "stop the application", docker("stop", "-t", stopGrace, appContainer))
	return true, err
}
