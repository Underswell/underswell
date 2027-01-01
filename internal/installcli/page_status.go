package installcli

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// wizardURL is the wizard's page.
func (m Images) wizardURL() string { return "http://" + m.consoleAddr() + "/app/first-run" }

// pageStatus is the end of status with no project: the console's address while its page runs, and the steps that are
// left. A step is left out only when it is known to be done; the accounts are counted only in a database that runs, since
// status changes nothing. Without a console it is the one next command.
func pageStatus(ctx context.Context, std IO, env Env, runs, database bool) {
	open, none := openProjects(ctx, env), "project: none; "
	for _, line := range open {
		fmt.Fprintln(std.Stdout, line)
		none = ""
	}
	if !runs && env.Images.Console == "" {
		if none != "" {
			fmt.Fprintln(std.Stdout, none+"next: underswell project add [NAME] FOLDER")
		}
		return
	}
	if runs {
		fmt.Fprintln(std.Stdout, none+"the console is at "+env.Images.consoleURL())
	} else {
		fmt.Fprintln(std.Stdout, none+"the console is not running; next: underswell up")
	}
	var steps []string
	n, err := 0, errors.New("the database does not run")
	if database {
		n, err = countAccounts(ctx, env)
	}
	switch {
	case err != nil:
		steps = append(steps, nextSteps[0]+"    # whether an account exists could not be read")
	case n == 0:
		steps = append(steps, nextSteps[0]+"    # it prints the address that creates your account")
	}
	if env.Images.Providers != "" { // one that needs a sign-in does not count as a step done
		if out, err := leftOut(ctx, IO{Stdout: io.Discard}, env); err == nil && len(out) > 0 {
			if m, err := withSessions(env.Images, env.StateDir, out...); err == nil {
				env.Images = m
			}
		}
	}
	if env.Images.Providers == "" {
		steps = append(steps, nextSteps[1])
	}
	if len(open) == 0 {
		steps = append(steps, nextSteps[2])
	}
	for i, step := range steps {
		if i == 0 {
			fmt.Fprintln(std.Stdout, "steps left:")
		}
		fmt.Fprintln(std.Stdout, step)
	}
}

// wizardStatus is the rest of status with no project while underswell wizard runs: its lock refuses the terminal's
// steps.
func wizardStatus(std IO, env Env) {
	fmt.Fprintln(std.Stdout, "project: none; the setup wizard runs at "+env.Images.wizardURL())
	fmt.Fprintln(std.Stdout, "next: finish the cards in the browser while underswell wizard runs; with no account yet, underswell wizard prints a new link")
}
