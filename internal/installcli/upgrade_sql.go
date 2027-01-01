package installcli

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// The SQL an upgrade reads, as the database's superuser through the database container's local
// socket, as versionCmd reads the version. Every read answers an integer or text built in SQL, never
// a bare boolean (the J lesson). None names a relation the guards keep to internal/storage (the
// settled reads and the written ports).
const (
	sqlDatabaseSize = "select pg_database_size('underswell')"
	sqlTables       = "select count(*) from pg_class c join pg_namespace n on n.oid = c.relnamespace where n.nspname = 'uw' and c.relkind = 'r'"
	// The rows of every ordinary table of the schema, as NAME=COUNT words in name order: each count is
	// read by query_to_xml, so no table is named here.
	sqlRows = "select string_agg(c.relname || '=' || (xpath('/row/n/text()', query_to_xml(format('select count(*) as n from uw.%I', c.relname)," +
		" false, true, '')))[1]::text, ' ' order by c.relname) from pg_class c join pg_namespace n on n.oid = c.relnamespace" +
		" where n.nspname = 'uw' and c.relkind = 'r'"
	sqlAssignment = "select coalesce((select id || ' ' || digest from uw.model_assignment_current), '-')"
	sqlAddedRows  = "select count(*) from uw.%s where added_schema > %d"
	sqlSessions   = "select count(*) from pg_stat_activity where datname = 'underswell' and pid <> pg_backend_pid()"
)

// psqlCmd runs one statement on database in the database container.
func psqlCmd(database, statement string) Cmd {
	return docker("exec", dbContainer, "psql", "-X", "-At", "-v", "ON_ERROR_STOP=1", "-p", "5434", "-U", "underswell",
		"-d", database, "-c", statement)
}

// sqlText is the answer of one statement on the database underswell, trimmed.
func sqlText(ctx context.Context, env Env, what, statement string) (string, error) {
	res, err := must(ctx, env.Runner, what, psqlCmd("underswell", statement))
	return strings.TrimSpace(res.Stdout), err
}

// sqlInt is the integer answer of one statement on the database underswell.
func sqlInt(ctx context.Context, env Env, what, statement string) (int64, error) {
	text, err := sqlText(ctx, env, what, statement)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, errors.New(what + ": the database did not answer a number")
	}
	return n, nil
}
