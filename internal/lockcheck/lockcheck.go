// Package lockcheck is the engine lock check option A-i: one read-only command that tells the
// owner, after a unit stop, whether the engine lock of the manifest's database is still held.
//
//	uw-lock-check --manifest <reviewed-drain-manifest>
//
// It reads the same reviewed manifest as uw-drain-check, schema unchanged, and uses only its
// cluster and its reader password file's path. It reads pg_locks as uw_reader and takes no lock.
// It prints host, port, database, key, the number of reads and FREE, HELD or REFUSED, and exits 0
// only on FREE, 1 on HELD or REFUSED and 2 when its arguments are wrong. No output names a secret.
package lockcheck

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"underswell/internal/draincheck"
	"underswell/internal/storage"
)

// ReReadBound and ReReadInterval are the re-read bound: a provisional 30 seconds in all, one read per second. The
// bound runs from the command's start and covers the connection, every read and every wait (cleaner r1 F1): the
// first read is due at the start, each next one a second after the previous one began, so at most 30 reads (at 0,
// 1, ..., 29 seconds when connection and reads take no time); a lost second is dropped, not caught up (cleaner r2
// F2). Each read runs under the bound's deadline. A lock still held at the last read inside the bound is HELD; a
// read that has not ended by the deadline, or ends after it, is REFUSED, never FREE. If a measured kill-to-FREE
// time passes 15 seconds the bound goes back to the owner; no agent raises it.
const (
	ReReadBound    = 30 * time.Second
	ReReadInterval = time.Second
)

// Result is the command's verdict.
type Result string

const (
	Free    Result = "FREE"
	Held    Result = "HELD"
	Refused Result = "REFUSED"
)

// Reader reads once whether the engine lock is held.
type Reader func(ctx context.Context) (bool, error)

// Env is what Run opens and how it waits; each part can be replaced.
type Env struct {
	// Open connects to the manifest's cluster as uw_reader and returns the read and its close.
	Open func(context.Context, draincheck.Manifest) (Reader, func(), error)
	// Sleep waits d or returns the context's error.
	Sleep func(context.Context, time.Duration) error
	// Now reads the clock the bound is measured on (time.Now when nil).
	Now func() time.Time
	// WithDeadline ends a context at the bound's end (context.WithDeadline when nil).
	WithDeadline func(context.Context, time.Time) (context.Context, context.CancelFunc)
}

// Real is the installed command's Env.
func Real() Env {
	return Env{Open: OpenReader, Sleep: Sleep, Now: time.Now, WithDeadline: context.WithDeadline}
}

// Run parses the arguments, reads the manifest, connects and reads the lock until it is FREE or the
// bound passes.
func Run(ctx context.Context, args []string, env Env, stdout, stderr io.Writer) int {
	if env.Now == nil {
		env.Now = time.Now
	}
	if env.WithDeadline == nil {
		env.WithDeadline = context.WithDeadline
	}
	start := env.Now()
	end := start.Add(ReReadBound)
	ctx, cancel := env.WithDeadline(ctx, end)
	defer cancel()
	fs := flag.NewFlagSet("uw-lock-check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("manifest", "", "")
	if err := fs.Parse(args); err != nil || *path == "" || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: uw-lock-check --manifest <reviewed-drain-manifest>")
		return 2
	}
	m, reason := readManifest(*path)
	if reason == "" {
		fmt.Fprintf(stdout, "host: %s\nport: %d\ndatabase: %s\n", m.Cluster.Host, m.Cluster.Port, m.Cluster.Database)
	}
	fmt.Fprintf(stdout, "key: %d\n", storage.EngineLockKey())
	if reason != "" {
		return report(stdout, Refused, 0, reason)
	}
	read, closeRead, err := env.Open(ctx, m)
	if err != nil {
		return report(stdout, Refused, 0, "cannot connect to the manifest's cluster as uw_reader")
	}
	defer closeRead()
	result, reads, reason := verdict(ctx, read, env, start, end)
	return report(stdout, result, reads, reason)
}

// verdict reads at start, then each read one second after the previous read began, while a read is
// due before end, and stops at the first FREE or error. A second lost to a slow connection or a slow
// read is dropped, never caught up (cleaner r2 F2): no two reads begin less than a second apart.
// Every read runs under ctx, which ends at end.
func verdict(ctx context.Context, read Reader, env Env, start, end time.Time) (Result, int, string) {
	reads := 0
	var last time.Time
	for {
		due := start
		if reads > 0 {
			due = last.Add(ReReadInterval)
		}
		if !due.Before(end) {
			return Held, reads, ""
		}
		if now := env.Now(); !now.Before(end) {
			if reads == 0 {
				return Refused, 0, "the bound passed before the first read"
			}
			return Held, reads, ""
		} else if wait := due.Sub(now); wait > 0 {
			if err := env.Sleep(ctx, wait); err != nil {
				return Refused, reads, "interrupted"
			}
		}
		last = env.Now()
		reads++
		held, err := read(ctx)
		now := env.Now()
		switch {
		case now.After(end) || err != nil && !now.Before(end):
			return Refused, reads, "the bound passed during a read"
		case errors.Is(err, storage.ErrWrongDatabase):
			return Refused, reads, "the session is on a database other than the manifest's"
		case errors.Is(err, storage.ErrWrongLogin):
			return Refused, reads, "the login is not uw_reader"
		case err != nil:
			return Refused, reads, "the read of pg_locks failed"
		case !held:
			return Free, reads, ""
		}
	}
}

func report(stdout io.Writer, r Result, reads int, reason string) int {
	fmt.Fprintf(stdout, "reads: %d\n", reads)
	if reason != "" {
		fmt.Fprintf(stdout, "result: %s (%s)\n", r, reason)
	} else {
		fmt.Fprintf(stdout, "result: %s\n", r)
	}
	if r == Free {
		return 0
	}
	return 1
}

// readManifest reads uw-drain-check's manifest with its own parser and refuses one this check
// cannot use. The reason names no value.
func readManifest(path string) (draincheck.Manifest, string) {
	f, err := os.Open(path)
	if err != nil {
		return draincheck.Manifest{}, "the manifest cannot be read"
	}
	defer f.Close()
	m, err := draincheck.ParseManifest(f)
	if err != nil || m.Schema != draincheck.ManifestSchema {
		return draincheck.Manifest{}, "the manifest is not a reviewed " + draincheck.ManifestSchema + " manifest"
	}
	c := m.Cluster
	if c.Host == "" || c.Port < 1 || c.Port > 65535 || c.Database == "" || !filepath.IsAbs(m.ReaderPasswordFile) {
		return draincheck.Manifest{}, "the manifest names no complete cluster or no absolute reader password file"
	}
	return m, ""
}

// OpenReader reads the reader password from the manifest's file path, connects to the manifest's
// cluster as uw_reader and returns the lock read for the manifest's database. The password is
// cleared after use and never printed.
func OpenReader(ctx context.Context, m draincheck.Manifest) (Reader, func(), error) {
	pw, err := os.ReadFile(m.ReaderPasswordFile)
	if err != nil {
		return nil, nil, errors.New("the reader password file cannot be read")
	}
	conn := storage.Conn{Host: m.Cluster.Host, Port: m.Cluster.Port, Database: m.Cluster.Database, User: storage.RoleReader, Password: strings.TrimSpace(string(pw))}
	clear(pw)
	pool, err := storage.Connect(ctx, conn, storage.SchemaName)
	conn.Password = ""
	if err != nil {
		return nil, nil, fmt.Errorf("connect to %s", m.Cluster)
	}
	database := m.Cluster.Database
	read := func(ctx context.Context) (bool, error) { return storage.ReadEngineLock(ctx, pool, database) }
	return read, pool.Close, nil
}

// Sleep waits d or until ctx ends.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
