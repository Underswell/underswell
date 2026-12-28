package installcli

import (
	"fmt"
	"strings"
	"time"
)

// beforeMigration is M1: the dump of B1 there with its SHA-256, no session but the reader's own (up
// to five reads a second apart: uw-migrate waits 5 s for a lock), an entry for every model assignment
// key of this release again (nothing can store a revision now), and the rows and the current model
// assignment, the facts of the read-backs.
func (u *upgradeRun) beforeMigration() error {
	if sum := u.volumeSum(u.known("dump")); u.known("dump") == "" || sum != u.known("dump-sha256") {
		return fmt.Errorf("the dump %q is not there with its SHA-256: nothing was migrated", u.known("dump"))
	}
	for i := 1; ; i++ {
		n, err := sqlInt(u.ctx, u.env, "count the sessions", sqlSessions)
		if err != nil {
			return err
		}
		if n == 0 {
			break
		}
		if i == 5 {
			return fmt.Errorf("%d sessions are connected to the database: nothing was migrated", n)
		}
		u.env.Sleep(time.Second)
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
