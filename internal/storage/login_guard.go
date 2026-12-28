package storage

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
)

// A recorded finding (2026-11-18-r67-pgenv-libpq-environment.md): every login of an Underswell
// process takes its target and password from its Conn alone, and plain TCP never leaves the
// machine.

var (
	// ErrLibpqEnvironment refuses a login while a libpq variable that pgx reads is set.
	ErrLibpqEnvironment = errors.New("a libpq environment variable is set in the process environment")
	// ErrNotLoopback refuses a Conn whose host is not a loopback address or a unix socket path.
	ErrNotLoopback = errors.New("the database host is not a loopback address or a unix socket path")
)

// libpqEnvironment is every libpq variable pgx reads when it parses a base config: the name map of
// pgconn's parseEnvSettings (pgx v5.12.0, pgconn/config.go:723-749). A drift check in this
// package compares it with pgx's own list in the module's source and fails on any difference.
var libpqEnvironment = []string{
	"PGHOST", "PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD", "PGPASSFILE", "PGAPPNAME",
	"PGCONNECT_TIMEOUT", "PGSSLMODE", "PGSSLKEY", "PGSSLCERT", "PGSSLCERTMODE", "PGSSLSNI",
	"PGSSLROOTCERT", "PGSSLPASSWORD", "PGSSLNEGOTIATION", "PGTARGETSESSIONATTRS", "PGSERVICE",
	"PGSERVICEFILE", "PGTZ", "PGOPTIONS", "PGMINPROTOCOLVERSION", "PGMAXPROTOCOLVERSION",
	"PGCHANNELBINDING", "PGREQUIREAUTH",
}

// refuseLogin runs before a base config is parsed, on both paths (connConfig and poolConfig), so
// nothing is read from the libpq environment and no byte is sent to a refused host. The error
// names the variable, never its value.
func refuseLogin(c Conn) error {
	for _, name := range libpqEnvironment {
		if _, set := os.LookupEnv(name); set {
			return fmt.Errorf("%w: %s is set (an empty value counts); unset it: a login takes its target and password only from its Conn", ErrLibpqEnvironment, name)
		}
	}
	if strings.HasPrefix(c.Host, "/") {
		return nil
	}
	if ip := net.ParseIP(c.Host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("%w: %q", ErrNotLoopback, c.Host)
}
