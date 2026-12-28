// Package migratecmd is uw-migrate: the one command that brings an existing database to the binary's last
// migration, as uw_owner. It takes every missing step, one transaction each, with the version read back
// after each, and adds --probe. Only the operator runs it against production, by a written procedure. It
// refuses without --apply, reads the owner password only from --password-file (never from argv or the
// environment) and prints none of it.
package migratecmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"underswell/internal/storage"
)

// IO is the command's two output streams.
type IO struct{ Stdout, Stderr io.Writer }

// Store is what uw-migrate needs of storage: the binary's own last migration, the database's
// version and the migration itself.
type Store interface {
	EmbeddedVersion() (int64, error)
	MigrationVersion(ctx context.Context, owner storage.Conn) (int64, error)
	// Migrate applies the next migration only, in its own transaction.
	Migrate(ctx context.Context, owner storage.Conn) error
	// Probe runs the read-only probes of the migrations after from up to to.
	Probe(ctx context.Context, owner storage.Conn, from, to int64) ([]storage.ProbeResult, error)
}

const usage = "usage: uw-migrate --apply|--probe --password-file <file> [--host 127.0.0.1] [--port 5432] [--database underswell]\n" +
	"  --apply applies every missing migration up to the binary's last as uw_owner, one at a time; --probe runs the\n" +
	"  read-only probes of the steps a run would apply and migrates nothing; without either it does nothing\n"

// Run is the whole command; it returns the exit code: 0 done or nothing to do, 1 refused or failed,
// 2 a usage error.
func Run(ctx context.Context, args []string, std IO, store Store) int {
	fs := flag.NewFlagSet("uw-migrate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	apply := fs.Bool("apply", false, "")
	probe := fs.Bool("probe", false, "")
	passwordFile := fs.String("password-file", "", "")
	conn := storage.Conn{User: storage.RoleOwner}
	fs.StringVar(&conn.Host, "host", "127.0.0.1", "")
	fs.IntVar(&conn.Port, "port", 5432, "")
	fs.StringVar(&conn.Database, "database", "underswell", "")
	// A flag error never echoes the arguments: one of them may be a password.
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *apply == *probe {
		fmt.Fprint(std.Stderr, usage)
		return 2
	}
	password, err := readPassword(*passwordFile)
	if err != nil {
		fmt.Fprintf(std.Stderr, "uw-migrate: refused: %v\n", err)
		return 1
	}
	conn.Password = password
	last, err := store.EmbeddedVersion()
	if err != nil || last < 1 {
		fmt.Fprintf(std.Stderr, "uw-migrate: refused: this binary's last migration cannot be read\n")
		return 1
	}
	if *probe {
		return probeSteps(ctx, std, store, conn, last)
	}
	return applySteps(ctx, std, store, conn, last)
}

// probeSteps runs the probes of the steps a run would apply and migrates nothing. It refuses at 2/3
// of the statement timeout or on an offending row.
func probeSteps(ctx context.Context, std IO, store Store, conn storage.Conn, last int64) int {
	version, err := store.MigrationVersion(ctx, conn)
	if err != nil {
		fmt.Fprintf(std.Stderr, "uw-migrate: read the version: %v\n", err)
		return 1
	}
	fmt.Fprintf(std.Stdout, "uw-migrate: the database is at version %d\n", version)
	if version == last {
		fmt.Fprintln(std.Stdout, "uw-migrate: nothing to apply")
		return 0
	}
	if version < 1 || version > last {
		fmt.Fprintf(std.Stderr, "uw-migrate: refused: the database is at version %d; this command migrates a database at version 1 to %d up to %d\n", version, last-1, last)
		return 1
	}
	results, err := store.Probe(ctx, conn, version, last)
	if err != nil {
		fmt.Fprintf(std.Stderr, "uw-migrate: %v; nothing was migrated\n", err)
		return 1
	}
	for _, r := range results {
		fmt.Fprintf(std.Stdout, "uw-migrate: probe %s: %d rows, %d offending, %d ms\n", r.File, r.Rows, r.Offending, r.Millis)
	}
	for _, r := range results {
		switch {
		case r.Offending > 0:
			fmt.Fprintf(std.Stderr, "uw-migrate: refused: probe %s found %d offending rows; nothing was migrated\n", r.File, r.Offending)
			return 1
		case r.Millis >= storage.ProbeLimitMillis:
			fmt.Fprintf(std.Stderr, "uw-migrate: refused: probe %s took %d ms, at or over %d ms (2/3 of the statement timeout); nothing was migrated\n", r.File, r.Millis, storage.ProbeLimitMillis)
			return 1
		}
	}
	if len(results) == 0 {
		fmt.Fprintf(std.Stdout, "uw-migrate: no probe for migrations %d to %d; nothing was written\n", version+1, last)
		return 0
	}
	fmt.Fprintln(std.Stdout, "uw-migrate: the probes pass; nothing was written")
	return 0
}

// applySteps brings the database to the last migration, one step at a time, each read back.
func applySteps(ctx context.Context, std IO, store Store, conn storage.Conn, last int64) int {
	version, err := store.MigrationVersion(ctx, conn)
	if err != nil {
		fmt.Fprintf(std.Stderr, "uw-migrate: read the version: %v\n", err)
		return 1
	}
	fmt.Fprintf(std.Stdout, "uw-migrate: the database is at version %d\n", version)
	if version == last {
		fmt.Fprintln(std.Stdout, "uw-migrate: nothing to apply")
		return 0
	}
	if version < 1 || version > last {
		fmt.Fprintf(std.Stderr, "uw-migrate: refused: the database is at version %d; this command migrates a database at version 1 to %d up to %d\n", version, last-1, last)
		return 1
	}
	// Every missing step in order, each committed alone and read back: a stop leaves the database at
	// the last committed step, and the output says which.
	for step := version + 1; step <= last; step++ {
		if err := store.Migrate(ctx, conn); err != nil {
			fmt.Fprintf(std.Stderr, "uw-migrate: apply migration %03d: %v; it stays at %d\n", step, err, step-1)
			return 1
		}
		after, err := store.MigrationVersion(ctx, conn)
		if err != nil {
			fmt.Fprintf(std.Stderr, "uw-migrate: read the version: %v\n", err)
			return 1
		}
		if after != step {
			fmt.Fprintf(std.Stderr, "uw-migrate: the database is at version %d after migration %03d, want %d; it stays at %d\n", after, step, step, after)
			return 1
		}
		fmt.Fprintf(std.Stdout, "uw-migrate: applied migration %03d; the database is at version %d\n", step, after)
	}
	return 0
}

// readPassword reads the owner password from its file, without its trailing newline.
func readPassword(path string) (string, error) {
	if path == "" {
		return "", errors.New("--password-file is required")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("the password file cannot be read")
	}
	password := strings.TrimRight(string(b), "\r\n")
	if password == "" {
		return "", errors.New("the password file is empty")
	}
	return password, nil
}

// Storage is the Store of the real binary: the storage package's own functions.
type Storage struct{}

func (Storage) EmbeddedVersion() (int64, error) { return storage.EmbeddedVersion() }

func (Storage) MigrationVersion(ctx context.Context, owner storage.Conn) (int64, error) {
	return storage.MigrationVersion(ctx, owner)
}

func (Storage) Migrate(ctx context.Context, owner storage.Conn) error {
	return storage.MigrateByOne(ctx, owner)
}

func (Storage) Probe(ctx context.Context, owner storage.Conn, from, to int64) ([]storage.ProbeResult, error) {
	return storage.Probe(ctx, owner, from, to)
}
