package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"underswell/internal/auth"
)

// accountNameCmd asks the database for the first console account's name, as accountsCmd asks for their number.
func accountNameCmd() Cmd {
	return docker("exec", dbContainer, "psql", "-X", "-At", "-v", "ON_ERROR_STOP=1", "-p", "5434", "-U", "underswell",
		"-d", "underswell", "-c", "select username from uw.accounts where is_first")
}

// accountName is the name the database holds for the first account, in whose name the commands of the host act: a new
// installation calls it underswell, one of before the person's name on this machine. The database runs.
func accountName(ctx context.Context, env Env) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	res, err := must(ctx, env.Runner, "read the first account's name", accountNameCmd())
	if err != nil {
		return "", fmt.Errorf("%w; %s", err, accountUnread)
	}
	name := strings.TrimSuffix(res.Stdout, newline)
	if name == "" {
		return "", noAccountYet(env)
	}
	if auth.ValidateUsername(name) != nil {
		return "", errors.New("read the first account's name: the database did not answer one name; " + accountUnread)
	}
	return name, nil
}

// noAccountYet refuses a command of the first account, with the way that creates it here.
func noAccountYet(env Env) error {
	_, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return err
	}
	next := "underswell enroll"
	if nextStep(accountNone, registered, env.Images.Console != "") == stepPage {
		next = "underswell up prints the address that creates it"
	}
	return errors.New("there is no console account yet: nothing was changed; next: " + next)
}
