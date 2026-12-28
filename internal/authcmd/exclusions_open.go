package authcmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/exclusions"
	"underswell/internal/storage"
)

// ExclusionsOpener gives the exclusions commands their service, connected as uw_reader and uw_ledger with the passwords read
// from the files in the secrets directory, the store that says which account is the first, connected as uw_auth, and a close
// function (DefaultExclusions in the real binary).
type ExclusionsOpener func(ctx context.Context, o Options, secretsDir string) (exclusions.Service, accountStore, func(), error)

// DefaultExclusions connects as uw_reader and as uw_ledger, with the passwords read from pg_reader_password and
// pg_ledger_password in the secrets directory, and as uw_auth, with the password in Options.PGPasswordFile, and gives the service
// over the settled reader and the exclusion writer, and the first account's lookup.
func DefaultExclusions(ctx context.Context, o Options, dir string) (exclusions.Service, accountStore, func(), error) {
	var pools []*pgxpool.Pool
	closeAll := func() {
		for _, p := range pools {
			p.Close()
		}
	}
	connect := func(role, file string) (*pgxpool.Pool, error) {
		pw, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("%s password file: %w", role, err)
		}
		defer clear(pw)
		p, err := storage.Connect(ctx, storage.Conn{Host: o.PGHost, Port: o.PGPort, Database: o.PGDatabase, User: role, Password: strings.TrimSpace(string(pw))}, storage.SchemaName)
		if err == nil {
			pools = append(pools, p)
		}
		return p, err
	}
	fail := func(err error) (exclusions.Service, accountStore, func(), error) {
		closeAll()
		return exclusions.Service{}, nil, nil, err
	}
	rp, err := connect(storage.RoleReader, filepath.Join(dir, "pg_reader_password"))
	if err != nil {
		return fail(err)
	}
	lp, err := connect(storage.RoleLedger, filepath.Join(dir, "pg_ledger_password"))
	if err != nil {
		return fail(err)
	}
	if o.PGPasswordFile == "" {
		return fail(errors.New("--pg-password-file is required: the file that holds the uw_auth password"))
	}
	ap, err := connect(storage.RoleAuth, o.PGPasswordFile)
	if err != nil {
		return fail(err)
	}
	reads, err := storage.NewReaderDB(ctx, rp)
	if err != nil {
		return fail(err)
	}
	decisions, err := storage.NewDecisionDB(ctx, lp)
	if err != nil {
		return fail(err)
	}
	return exclusions.Service{Reads: reads.SettledReader(), Writes: storage.NewExclusionWriterOf(decisions)}, authOwners{ap}, closeAll, nil
}
