package installcli

import (
	"regexp"
	"strings"
)

// The SQL of a rollback's restore, run on the database postgres of the same cluster: a database
// cannot be renamed while a session is on it. NAME stands for the restored copy.
const (
	// The sorted ACL, owner, encoding, collate and ctype of a database, as five words (W26's dbinfo).
	sqlDBInfo = "select coalesce(nullif(array_to_string(array(select x::text from unnest(datacl) x order by 1), ','), ''), '-')" +
		" || ' ' || pg_get_userbyid(datdba) || ' ' || pg_encoding_to_char(encoding) || ' ' || datcollate || ' ' || datctype" +
		" from pg_database where datname = 'NAME'"
	// The grants of underswell, given to NAME: CONNECT revoked from PUBLIC, then every grant again.
	sqlCopyGrants = "do $$ declare r record; begin" +
		" if (select datacl from pg_database where datname = 'underswell') is not null then" +
		" revoke all on database NAME from public;" +
		" for r in select a.grantee, a.privilege_type from pg_database d, aclexplode(d.datacl) a where d.datname = 'underswell' loop" +
		" execute format('grant %s on database NAME to %s', r.privilege_type," +
		" case when r.grantee = 0 then 'public' else quote_ident(pg_get_userbyid(r.grantee)) end);" +
		" end loop; end if; end $$"
	sqlVersion = "select max(version_id) from uw.goose_db_version where is_applied"
	// The restored copy, like underswell: its owner, encoding, collate and ctype from sqlDBInfo.
	sqlCreateCopy = "create database NAME owner %s template template0 encoding '%s' lc_collate '%s' lc_ctype '%s'"
	// The swap, one statement: underswell to the kept name, the copy to underswell.
	sqlSwap = "alter database underswell rename to KEPT; alter database NAME rename to underswell"
)

// dbWord is one word of sqlDBInfo that may be written back into a statement.
var dbWord = regexp.MustCompile(`^[A-Za-z0-9_.@-]+$`)

// on puts the restored copy's name into a statement.
func on(statement, name string) string { return strings.ReplaceAll(statement, "NAME", name) }

// keptName is a database name of a release at a stamp: underswell_v1_2_0_20261212t010000z.
func keptName(version, stamp string) string {
	return "underswell_" + strings.NewReplacer(".", "_", "-", "_").Replace(version) + "_" + strings.ToLower(stamp)
}
