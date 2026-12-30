package installcli

import (
	"context"
	"errors"
	"time"
)

// The wait for the wizard: a poll every 2 seconds, and 60 seconds of the clock without a good one end it.
const (
	wizardPause  = 2 * time.Second
	wizardSilent = 60 * time.Second
)

const (
	wizardUnreachable = "the wizard does not answer; underswell status shows it; underswell wizard starts it again"
	wizardExpired     = "the setup code has expired and no account exists: run underswell wizard for a new link"
)

// errWizardSilent is the end of a wait that heard nothing good in time.
var errWizardSilent = errors.New(wizardUnreachable)

// pause sleeps the poll's pause, or only what is left of the deadline.
func pause(env Env, deadline time.Time) {
	if left := deadline.Sub(env.Now()); left > 0 {
		env.Sleep(min(wizardPause, left))
	}
}

// wizardReady waits until the application just started answers as the wizard, before one deadline.
func wizardReady(ctx context.Context, std IO, env Env) error {
	_, err := modeReady(ctx, std, env, "wizard")
	return err
}

// modeReady waits until the application just started answers in mode, before one deadline: "start" is the console's page.
func modeReady(ctx context.Context, std IO, env Env, mode string) (account any, err error) {
	deadline := env.Now().Add(wizardSilent)
	for {
		if ctx.Err() != nil {
			return nil, wizardInterrupted(std)
		}
		if !env.Now().Before(deadline) {
			return nil, errWizardSilent
		}
		bounded, cancel := context.WithTimeout(ctx, deadline.Sub(env.Now()))
		state, err := wizardState(bounded, env)
		cancel()
		// An answer that was on its way when the person stopped the command is not taken.
		if ctx.Err() != nil {
			return nil, wizardInterrupted(std)
		}
		if err == nil && state["mode"] == mode && env.Now().Before(deadline) {
			return state["account"], nil
		}
		pause(env, deadline)
	}
}

// waitAndApply polls the wizard and applies each request once, until an outcome of design section 5 ends it. A good
// cycle moves the deadline; nothing else does.
func waitAndApply(ctx context.Context, std IO, env Env) error {
	deadline := env.Now().Add(wizardSilent)
	applied := map[string]bool{}
	for {
		if ctx.Err() != nil {
			return wizardInterrupted(std)
		}
		if !env.Now().Before(deadline) {
			return errors.New(wizardUnreachable)
		}
		action, request := wizardPoll(ctx, env, deadline)
		switch {
		case action == "exit_new_code":
			return errors.New(wizardExpired)
		case action == "apply" && !applied[request.ID]:
			applied[request.ID] = true
			if end, err := applyRequest(ctx, std, env, request); end {
				return err
			}
			deadline = env.Now().Add(wizardSilent)
		case action != "failure":
			deadline = env.Now().Add(wizardSilent)
		}
		pause(env, deadline)
	}
}
