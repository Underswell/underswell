package installcli

import (
	"context"
	"errors"
	"fmt"
)

// wizardURL is the wizard's page.
func (m Images) wizardURL() string { return "http://" + m.consoleAddr() + "/app/first-run" }

// pageStatus is the end of status with no project: the console's address while its page runs, and the steps that are
// left. A step is left out only when it is known to be done; the accounts are counted only in a database that runs, since
// status changes nothing. Without a console it is the one next command.
func pageStatus(ctx context.Context, std IO, env Env, runs, database bool) {
	if !runs && env.Images.Console == "" {
		fmt.Fprintln(std.Stdout, "project: none; next: underswell project add [NAME] FOLDER")
		return
	}
	if runs {
		fmt.Fprintln(std.Stdout, "project: none; the console is at "+env.Images.consoleURL())
	} else {
		fmt.Fprintln(std.Stdout, "project: none; the console is not running; next: underswell up")
	}
	fmt.Fprintln(std.Stdout, "steps left:")
	n, err := 0, errors.New("the database does not run")
	if database {
		n, err = countAccounts(ctx, env)
	}
	switch {
	case err != nil:
		fmt.Fprintln(std.Stdout, nextSteps[0]+"    # whether an account exists could not be read")
	case n == 0:
		fmt.Fprintln(std.Stdout, nextSteps[0]+"    # it prints the address that creates your account")
	}
	if env.Images.Providers == "" {
		fmt.Fprintln(std.Stdout, nextSteps[1])
	}
	fmt.Fprintln(std.Stdout, nextSteps[2])
}

// wizardStatus is the rest of status with no project while underswell wizard runs: its lock refuses the terminal's
// steps.
func wizardStatus(std IO, env Env) {
	fmt.Fprintln(std.Stdout, "project: none; the setup wizard runs at "+env.Images.wizardURL())
	fmt.Fprintln(std.Stdout, "next: finish the cards in the browser while underswell wizard runs; with no account yet, underswell wizard prints a new link")
}
