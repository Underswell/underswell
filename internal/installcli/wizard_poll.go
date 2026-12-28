package installcli

import (
	"context"
	"time"

	"underswell/internal/wizard"
)

// wizardPoll reads the wizard once and says what to do: wait, apply, exit_new_code or failure. An answer that
// arrives at or after the deadline is a failure, and no read starts after it.
func wizardPoll(ctx context.Context, env Env, deadline time.Time) (string, wizard.Request) {
	none := wizard.Request{}
	ctx, cancel := context.WithTimeout(ctx, deadline.Sub(env.Now()))
	defer cancel()
	state, err := wizardState(ctx, env)
	switch {
	case !env.Now().Before(deadline) || err != nil || state["mode"] != "wizard":
		return "failure", none
	case state["account"] == "none" && state["code"] != "valid":
		return "exit_new_code", none
	}
	request, found, err := wizardPending(ctx, env)
	switch {
	case !env.Now().Before(deadline) || err != nil:
		return "failure", none
	case found:
		return "apply", request
	}
	return "wait", none
}
