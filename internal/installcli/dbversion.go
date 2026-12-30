package installcli

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// versionCmd asks the database for its version, the last migration applied to it. It runs psql
// inside the database container, as accountsCmd does: no secret is read and none is passed.
func versionCmd() Cmd {
	return docker("exec", dbContainer, "psql", "-X", "-At", "-v", "ON_ERROR_STOP=1", "-p", "5434", "-U", "underswell",
		"-d", "underswell", "-c", "select max(version_id) from uw.goose_db_version where is_applied")
}

// checkSchema refuses a database at another version than the release's schema, before anything
// starts on it: a newer command never starts a newer server on a database that was not migrated.
// The database is already running.
func checkSchema(ctx context.Context, env Env) error {
	n, err := readDBVersion(ctx, env)
	if err != nil {
		return err
	}
	next := "underswell upgrade"
	if n > schema {
		next = "underswell rollback"
	}
	if n != schema {
		return otherSchema(fmt.Sprintf("the database is at %d, this release runs on %d: nothing was started; next: %s", n, schema, next))
	}
	return nil
}

// otherSchema is checkSchema's refusal: its next step is the only thing to do.
type otherSchema string

func (e otherSchema) Error() string { return string(e) }

// readDBVersion is the database's version, the last migration applied to it.
func readDBVersion(ctx context.Context, env Env) (int, error) {
	res, err := must(ctx, env.Runner, "read the database version", versionCmd())
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(res.Stdout))
	if err != nil {
		return 0, errors.New("read the database version: the database did not answer a number")
	}
	return n, nil
}
