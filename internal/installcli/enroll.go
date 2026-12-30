package installcli

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"underswell/internal/wizard"
)

// accounts is the number of console accounts, with the database started first and at the
// release's schema (step 0).
func accounts(ctx context.Context, env Env) (int, error) {
	if err := startDatabase(ctx, env); err != nil {
		return 0, err
	}
	return countAccounts(ctx, env)
}

// countAccounts reads the number of console accounts of a database that runs; it changes nothing.
func countAccounts(ctx context.Context, env Env) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	if err := checkSchema(ctx, env); err != nil {
		return 0, err
	}
	res, err := must(ctx, env.Runner, "count the accounts", accountsCmd())
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(res.Stdout))
	if err != nil || n < 0 {
		return 0, errors.New("count the accounts: the database did not answer a number")
	}
	return n, nil
}

// handOver runs the enrollment on the terminal and reads its exit code for the person.
func handOver(ctx context.Context, std IO, env Env) error {
	fmt.Fprintln(std.Stdout, "enroll: the first console account is "+wizard.FirstUser+
		". Type its password twice (it is not shown). The account starts without TOTP: it signs in with its password alone.")
	code, err := env.Attach(ctx, enrollCmd(env.Images, wizard.FirstUser))
	switch {
	case err != nil:
		return fmt.Errorf("docker could not be run: %w", err)
	case code == 1:
		return errors.New("no account was created: the line above, from uw-auth, says why; run underswell enroll again")
	case code != 0:
		return fmt.Errorf("the enrollment container ended with exit %d: run underswell enroll again; if uw-auth did not say the account was created, none was", code)
	}
	fmt.Fprintln(std.Stdout, "enrolled: sign in as "+wizard.FirstUser+" with your password "+signInAt(env)+"; leave the TOTP code empty")
	return nil
}

// signInAt says where to sign in and when something answers there: with a console, up has started it, with a project or
// without one; without a console nothing answers before a project is added.
func signInAt(env Env) string {
	if env.Images.Console != "" {
		return "at " + env.Images.consoleURL() + " (underswell up starts it if it does not answer)"
	}
	return "at " + env.Images.consoleURL() + " once underswell project add has started the application"
}
