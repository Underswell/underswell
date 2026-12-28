package installcli

import (
	"fmt"
	"strings"
)

// swap ends R4: the copy given the grants of underswell and checked against them, no session, then
// one statement renames underswell to kept and the copy to underswell; the version is read back.
func (u *upgradeRun) swap(name, kept, info string) error {
	if _, err := u.postgres("give the copy the grants", on(sqlCopyGrants, name)); err != nil {
		return err
	}
	if got, err := u.postgres("read the copy's grants", on(sqlDBInfo, name)); err != nil || got != info {
		return fmt.Errorf("the restored copy %s has %q, underswell %q: underswell is unchanged", name, got, info)
	}
	if n, err := sqlInt(u.ctx, u.env, "count the sessions", sqlSessions); err != nil || n != 0 {
		return fmt.Errorf("%d sessions are connected to underswell (%v): underswell is unchanged", n, err)
	}
	if _, err := u.postgres("swap the names", on(strings.ReplaceAll(sqlSwap, "KEPT", kept), name)); err != nil {
		return err
	}
	if err := u.fact("kept", kept); err != nil {
		return err
	}
	if n, err := readDBVersion(u.ctx, u.env); err != nil || n != u.to.Schema {
		return fmt.Errorf("after the swap the database is at %d, not %d (%v)", n, u.to.Schema, err)
	}
	u.say("restored: underswell is the dump of %s at %d; the migrated database is kept as %s", u.known("upgrade"), u.to.Schema, kept)
	u.say("undo: alter database underswell rename to %s; alter database %s rename to underswell", name, kept)
	return nil
}

// postgres is the answer of one statement on the database postgres, trimmed.
func (u *upgradeRun) postgres(what, statement string) (string, error) {
	res, err := must(u.ctx, u.env.Runner, what, psqlCmd("postgres", statement))
	return strings.TrimSpace(res.Stdout), err
}
