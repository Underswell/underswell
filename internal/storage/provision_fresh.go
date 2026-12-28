package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
)

// ErrNotFresh is the strict provision's refusal, and uw-setup migrate's: something they would
// create already exists. Nothing was changed.
var ErrNotFresh = errors.New("refused: the cluster is not fresh")

var verifierText = regexp.MustCompile(`^SCRAM-SHA-256\$[0-9]+:[A-Za-z0-9+/=]+\$[A-Za-z0-9+/=]+:[A-Za-z0-9+/=]+$`)

// freshStatements are the strict provision's statements for the database db: the five roles, each
// with its SCRAM verifier computed in this process, the schema owned by uw_owner and the grants of
// Provision. No statement adopts an existing object, and none carries a cleartext password.
func freshStatements(db string, pw Passwords) ([]string, error) {
	roles := []struct{ name, password string }{
		{RoleOwner, pw.Owner}, {RoleEngine, pw.Engine}, {RoleLedger, pw.Ledger}, {RoleReader, pw.Reader}, {RoleAuth, pw.Auth},
	}
	var stmts []string
	for _, r := range roles {
		if r.password == "" {
			return nil, fmt.Errorf("provision: empty password for %s", r.name)
		}
		v, err := NewSCRAMVerifier(r.password)
		if err != nil {
			return nil, fmt.Errorf("provision: the verifier of %s: %w", r.name, err)
		}
		if !verifierText.MatchString(v) {
			return nil, fmt.Errorf("provision: the verifier of %s is malformed", r.name)
		}
		stmts = append(stmts, "CREATE ROLE "+r.name+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+v+"'")
	}
	quoted := pgx.Identifier{db}.Sanitize()
	return append(stmts,
		"CREATE SCHEMA "+SchemaName+" AUTHORIZATION "+RoleOwner,
		"REVOKE ALL ON SCHEMA "+SchemaName+" FROM PUBLIC",
		"GRANT USAGE ON SCHEMA "+SchemaName+" TO "+RoleEngine+", "+RoleLedger+", "+RoleReader+", "+RoleAuth,
		"REVOKE CONNECT ON DATABASE "+quoted+" FROM PUBLIC",
		"GRANT CONNECT ON DATABASE "+quoted+" TO "+RoleOwner+", "+RoleEngine+", "+RoleLedger+", "+RoleReader+", "+RoleAuth,
	), nil
}

// ProvisionFresh is the strict provision of uw-setup. In one transaction it reads what already
// exists and refuses, naming each existing object, if any of the five roles, the schema uw or the
// version table uw.goose_db_version exists; otherwise it creates the five roles with SCRAM
// verifiers computed in this process, the schema and the grants, and commits. A refusal or a
// failure rolls everything back. admin must be a superuser login on the target database. The
// adopting Provision never reaches the installed binary.
func ProvisionFresh(ctx context.Context, admin Conn, pw Passwords) error {
	stmts, err := freshStatements(admin.Database, pw)
	if err != nil {
		return err
	}
	cfg, err := connConfig(admin, "")
	if err != nil {
		return err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return fmt.Errorf("connect %s: %w", admin, err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	existing, err := existingObjects(ctx, tx)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return fmt.Errorf("%w: %s already exist; nothing was changed", ErrNotFresh, strings.Join(existing, ", "))
	}
	for i, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			// The statement is not quoted: a role statement holds a verifier.
			return fmt.Errorf("provision statement %d of %d failed, nothing was committed: %w", i+1, len(stmts), err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// existingObjects names, in a fixed order, each object the strict provision would create that
// already exists.
func existingObjects(ctx context.Context, tx pgx.Tx) ([]string, error) {
	var found []string
	for _, role := range []string{RoleOwner, RoleEngine, RoleLedger, RoleReader, RoleAuth} {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, role).Scan(&exists); err != nil {
			return nil, fmt.Errorf("look up role %s: %w", role, err)
		}
		if exists {
			found = append(found, "role "+role)
		}
	}
	var schema, table bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1), to_regclass($2) IS NOT NULL`,
		SchemaName, SchemaName+".goose_db_version").Scan(&schema, &table); err != nil {
		return nil, fmt.Errorf("look up the schema: %w", err)
	}
	if schema {
		found = append(found, "schema "+SchemaName)
	}
	if table {
		found = append(found, "table "+SchemaName+".goose_db_version")
	}
	return found, nil
}

// HasVersionTable reads, as owner and from the catalog only, whether the version table
// uw.goose_db_version exists; it creates nothing. uw-setup migrate applies the migrations only while
// it is absent.
func HasVersionTable(ctx context.Context, owner Conn) (bool, error) {
	var exists bool
	err := withMigrations(owner, func(db *sql.DB, _ *goose.Provider) error {
		var err error
		exists, err = versionTableExists(ctx, db)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("read the catalog as %s: %w", owner, err)
	}
	return exists, nil
}

func versionTableExists(ctx context.Context, db *sql.DB) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, "SELECT to_regclass('"+SchemaName+".goose_db_version') IS NOT NULL").Scan(&exists)
	return exists, err
}
