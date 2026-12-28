// Package storage is the PostgreSQL layer of attempts and the evidence ledger. Each runtime role
// has its own small type, so what a component can do is what its database role can do:
//
//	EngineStore    uw_engine  tasks, the live attempt table, settling
//	LedgerWriter   uw_ledger  the only writer of ledger entries
//	SettledReader  uw_reader  settled attempts and their ledger (judging reads this)
//	ProgressReader uw_reader  a "running" indicator with no result fields
package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Database roles. The owner is used only by Provision and Migrate.
const (
	RoleOwner  = "uw_owner"
	RoleEngine = "uw_engine"
	RoleLedger = "uw_ledger"
	RoleReader = "uw_reader"
	RoleAuth   = "uw_auth"

	// SchemaName is the schema that holds everything.
	SchemaName = "uw"
)

// Pool policy, applied from the first connection (values from the previous
// build, to be re-measured). The default isolation stays READ COMMITTED.
var poolPolicy = map[string]string{
	"statement_timeout":                   "30000", // ms
	"lock_timeout":                        "5000",
	"idle_in_transaction_session_timeout": "60000",
}

var (
	ErrAttemptOpen   = errors.New("an attempt is already open")
	ErrTaskNotFound  = errors.New("task not found")
	ErrTaskDecided   = errors.New("the task has an owner decision: it never runs again")
	ErrEngineRunning = errors.New("another engine holds the engine lock")
	ErrNotSettled    = errors.New("attempt is not settled")
	ErrAttemptClosed = errors.New("attempt is closed: its evidence set is settled")
	ErrLedgerRule    = errors.New("ledger rule broken")
	ErrSettleRefused = errors.New("settle refused")
	ErrUnknown       = errors.New("unknown attempt")
)

// Conn describes one database login. The password never appears in its string
// form, so it cannot leak through a log or an error message.
type Conn struct {
	Host     string
	Port     int
	Database string
	User     string
	Password string
}

func (c Conn) String() string   { return fmt.Sprintf("%s@%s:%d/%s", c.User, c.Host, c.Port, c.Database) }
func (c Conn) GoString() string { return c.String() }

func connConfig(c Conn, searchPath string) (*pgx.ConnConfig, error) {
	if err := refuseLogin(c); err != nil {
		return nil, err
	}
	cfg, err := pgx.ParseConfig("")
	if err != nil {
		return nil, fmt.Errorf("base connection config: %w", err)
	}
	applyConn(cfg, c, searchPath)
	return cfg, nil
}

func applyConn(cfg *pgx.ConnConfig, c Conn, searchPath string) {
	cfg.Host, cfg.Port, cfg.Database, cfg.User, cfg.Password = c.Host, uint16(c.Port), c.Database, c.User, c.Password
	// The base config read the libpq environment; a host list there (PGHOST, PGPORT) becomes
	// fallbacks that pgx would try after this host. The Conn is the only target, so none is kept;
	// without that environment pgx makes none here either.
	cfg.Fallbacks = nil
	// The login is plain TCP to a loopback host or a unix socket (refuseLogin), whatever TLS pgx's
	// defaults chose for their own default host.
	cfg.TLSConfig = nil
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = map[string]string{}
	}
	for k, v := range poolPolicy {
		cfg.RuntimeParams[k] = v
	}
	if searchPath != "" {
		cfg.RuntimeParams["search_path"] = searchPath
	}
}

func poolConfig(c Conn, searchPath string) (*pgxpool.Config, error) {
	if err := refuseLogin(c); err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig("")
	if err != nil {
		return nil, fmt.Errorf("base pool config: %w", err)
	}
	applyConn(cfg.ConnConfig, c, searchPath)
	return cfg, nil
}

// Connect opens a pool for one login with the pool policy applied.
func Connect(ctx context.Context, c Conn, searchPath string) (*pgxpool.Pool, error) {
	cfg, err := poolConfig(c, searchPath)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool for %s: %w", c, err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect %s: %w", c, err)
	}
	return pool, nil
}

func pgErrorCode(err error) (code, constraint string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName
	}
	return "", ""
}
