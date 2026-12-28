package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Passwords are the five role passwords. They come from 0600 files outside the
// repository in production and are never printed.
type Passwords struct {
	Owner, Engine, Ledger, Reader, Auth string
}

func (Passwords) String() string   { return "storage.Passwords{redacted}" }
func (Passwords) GoString() string { return "storage.Passwords{redacted}" }

// Provision creates the five roles (idempotent), sets their passwords, creates
// the schema owned by uw_owner and grants connection and schema usage. admin
// must be a superuser login on the target database. Object privileges are
// granted by the migration.
func Provision(ctx context.Context, admin Conn, pw Passwords) error {
	cfg, err := connConfig(admin, "")
	if err != nil {
		return err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return fmt.Errorf("connect %s: %w", admin, err)
	}
	defer conn.Close(ctx)

	for role, password := range map[string]string{RoleOwner: pw.Owner, RoleEngine: pw.Engine, RoleLedger: pw.Ledger, RoleReader: pw.Reader, RoleAuth: pw.Auth} {
		if password == "" {
			return fmt.Errorf("provision: empty password for %s", role)
		}
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, role).Scan(&exists); err != nil {
			return fmt.Errorf("look up role %s: %w", role, err)
		}
		if !exists {
			if _, err := conn.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION"); err != nil {
				return fmt.Errorf("create role %s: %w", role, err)
			}
		}
		var stmt string
		if err := conn.QueryRow(ctx, `SELECT format('ALTER ROLE %I PASSWORD %L', $1::text, $2::text)`, role, password).Scan(&stmt); err != nil {
			return fmt.Errorf("prepare password for %s: %w", role, err)
		}
		if _, err := conn.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("set password for %s: %w", role, err)
		}
	}
	db := pgx.Identifier{admin.Database}.Sanitize()
	statements := []string{
		"CREATE SCHEMA IF NOT EXISTS " + SchemaName + " AUTHORIZATION " + RoleOwner,
		"REVOKE ALL ON SCHEMA " + SchemaName + " FROM PUBLIC",
		"GRANT USAGE ON SCHEMA " + SchemaName + " TO " + RoleEngine + ", " + RoleLedger + ", " + RoleReader + ", " + RoleAuth,
		"REVOKE CONNECT ON DATABASE " + db + " FROM PUBLIC",
		"GRANT CONNECT ON DATABASE " + db + " TO " + RoleOwner + ", " + RoleEngine + ", " + RoleLedger + ", " + RoleReader + ", " + RoleAuth,
	}
	for _, s := range statements {
		if _, err := conn.Exec(ctx, s); err != nil {
			return fmt.Errorf("provision %q: %w", s, err)
		}
	}
	return nil
}

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrate applies the embedded migrations as uw_owner. The migration history
// lives in the schema and no runtime role can read it.
func Migrate(ctx context.Context, owner Conn) error {
	return withMigrations(owner, func(_ *sql.DB, p *goose.Provider) error {
		if _, err := p.Up(ctx); err != nil {
			return fmt.Errorf("apply migrations as %s: %w", owner, err)
		}
		return nil
	})
}

// MigrateByOne applies the next embedded migration only, in its own transaction, as uw_owner: the step
// uw-migrate repeats up to the last one, reading the version back after each. A database with nothing
// to apply is an error.
func MigrateByOne(ctx context.Context, owner Conn) error {
	return withMigrations(owner, func(_ *sql.DB, p *goose.Provider) error {
		if _, err := p.UpByOne(ctx); err != nil {
			return fmt.Errorf("apply the next migration as %s: %w", owner, err)
		}
		return nil
	})
}

// withMigrations runs use with a migration provider over the embedded files, connected as owner.
func withMigrations(owner Conn, use func(*sql.DB, *goose.Provider) error) error {
	cfg, err := connConfig(owner, SchemaName)
	if err != nil {
		return err
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("migration files: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, files)
	if err != nil {
		return fmt.Errorf("migration provider: %w", err)
	}
	return use(db, provider)
}

// EmbeddedVersion is the version of the last migration embedded in this binary, read from the
// migration file names (NNN_name.sql); it opens no database.
func EmbeddedVersion() (int64, error) {
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return 0, fmt.Errorf("migration files: %w", err)
	}
	var last int64
	for _, name := range names {
		number, _, ok := strings.Cut(path.Base(name), "_")
		v, err := strconv.ParseInt(number, 10, 64)
		if !ok || err != nil {
			return 0, fmt.Errorf("migration file %s has no version", path.Base(name))
		}
		last = max(last, v)
	}
	return last, nil
}

// MigrationVersion reads the database's migration version as uw_owner; it changes nothing. Goose's
// version read creates its version table and a version-0 row when the table is missing, so the
// catalog is asked first, and a database without the table is refused before goose is called.
func MigrationVersion(ctx context.Context, owner Conn) (int64, error) {
	var version int64
	err := withMigrations(owner, func(db *sql.DB, p *goose.Provider) error {
		var exists bool
		if err := db.QueryRowContext(ctx, "SELECT to_regclass('"+SchemaName+".goose_db_version') IS NOT NULL").Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("refused: the database has no migration version table %s.goose_db_version; nothing was written", SchemaName)
		}
		v, err := p.GetDBVersion(ctx)
		version = v
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("read the migration version as %s: %w", owner, err)
	}
	return version, nil
}
