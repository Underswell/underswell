package installcli

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// accounts is the number of console accounts, with the database started first and at the
// release's schema (step 0).
func accounts(ctx context.Context, env Env) (int, error) {
	if err := startDatabase(ctx, env); err != nil {
		return 0, err
	}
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
	fmt.Fprintln(std.Stdout, "enroll: the first console account is "+env.User+
		". Type its password twice (it is not shown). The account starts without TOTP: it signs in with its password alone.")
	code, err := env.Attach(ctx, enrollCmd(env.Images, env.User))
	switch {
	case err != nil:
		return fmt.Errorf("docker could not be run: %w", err)
	case code == 1:
		return errors.New("no account was created: the line above, from uw-auth, says why; run underswell enroll again")
	case code != 0:
		return fmt.Errorf("the enrollment container ended with exit %d: run underswell enroll again; if uw-auth did not say the account was created, none was", code)
	}
	fmt.Fprintln(std.Stdout, "enrolled: sign in with your username and password at "+env.Images.consoleURL()+
		" once underswell project add has started the application; leave the TOTP code empty")
	return nil
}
