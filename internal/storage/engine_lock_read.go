package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// EngineLockKey is the engine lock's advisory key, from the one constant engineLockKey. The lock
// check prints it; no other code spells the key.
func EngineLockKey() int64 { return engineLockKey }

// ErrWrongDatabase is a lock read whose session is on a database other than the one it was asked
// about (REFUSED on a database other than the manifest's).
var ErrWrongDatabase = errors.New("storage: the session is on another database")

// rowQuerier is the one method ReadEngineLock needs; a pool and a connection both have it.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// engineLockHeldSQL reads, without taking anything, whether a session holds the engine lock of
// the current database. PostgreSQL shows a bigint advisory key with its high half in classid, its
// low half in objid and objsubid 1. It names no advisory-lock function: it calls none.
const engineLockHeldSQL = `SELECT current_user, current_database(), EXISTS (
	SELECT 1 FROM pg_catalog.pg_locks l JOIN pg_catalog.pg_database d ON d.oid = l.database
	WHERE l.locktype = 'advisory' AND l.granted AND d.datname = current_database()
	  AND l.classid = ($1::bigint >> 32)::oid AND l.objid = ($1::bigint & 4294967295)::oid AND l.objsubid = 1)`

// ReadEngineLock reports whether the engine lock of database is held. It reads pg_locks as
// uw_reader and takes no lock. A login other than uw_reader is ErrWrongLogin; a session on any
// database other than database is ErrWrongDatabase. Errors name no secret.
func ReadEngineLock(ctx context.Context, q rowQuerier, database string) (bool, error) {
	if q == nil {
		return false, errors.New("storage: no session for the lock read")
	}
	var user, current string
	var held bool
	if err := q.QueryRow(ctx, engineLockHeldSQL, engineLockKey).Scan(&user, &current, &held); err != nil {
		return false, fmt.Errorf("storage: read pg_locks: %w", err)
	}
	if user != readerRole {
		return false, fmt.Errorf("%w: the lock read is connected as %q, want %s", ErrWrongLogin, user, readerRole)
	}
	if current != database {
		return false, fmt.Errorf("%w: %q, want %q", ErrWrongDatabase, current, database)
	}
	return held, nil
}
