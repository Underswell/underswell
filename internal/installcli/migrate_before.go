package installcli

import (
	"fmt"
	"strings"
	"time"
)

// noSessions waits until no session but the reader's own is connected, up to five reads a second
// apart: a running application holds one, so does a uw-migrate that a killed run left.
func (u *upgradeRun) noSessions() error {
	for i := 1; ; i++ {
		n, err := sqlInt(u.ctx, u.env, "count the sessions", sqlSessions)
		if err != nil {
			return err
		}
		if n == 0 {
			break
		}
		if i == 5 {
			return fmt.Errorf("%d sessions are connected to the database: this run migrated nothing", n)
		}
		u.env.Sleep(time.Second)
	}
	return nil
}

// beforeMigration is M1: the dump held, the keys, then the facts of the read-backs.
func (u *upgradeRun) beforeMigration() error {
	if !u.dumpHeld() {
		if err := u.backUp(); err != nil {
			return err
		}
	}
	if err := u.coveredKeys(); err != nil {
		return err
	}
	rows, err := sqlText(u.ctx, u.env, "read the rows", sqlRows)
	if err != nil {
		return err
	}
	a, err := sqlText(u.ctx, u.env, "read the model assignment", sqlAssignment)
	if err != nil {
		return err
	}
	if err := u.fact("rows", rows); err != nil {
		return err
	}
	u.say("migrate: %d tables read, the model assignment %s", len(strings.Fields(rows)), a)
	return u.fact("assignment", a)
}
