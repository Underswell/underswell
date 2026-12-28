package installcli

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// health is H1 to H6, ten seconds after the start: the application runs this release's image with no restart and
// the rendered argv, the console answers through the forwarder, its log holds no start refusal, the database is
// at the schema with the model assignment and the accounts as before, and the project volume's refs are the
// bundle's (nothing landed) with the delivery watch running. It runs no task. An upgrade that goes on after its
// start finds an application that was in use: another model assignment and other refs are the work of its users
// then.
func (u *upgradeRun) health() error {
	var miss []string
	if n, err := readDBVersion(u.ctx, u.env); err != nil || n != schema {
		miss = append(miss, fmt.Sprintf("H5 the database is at %d", n))
	}
	a, err := sqlText(u.ctx, u.env, "read the model assignment", sqlAssignment)
	if was := u.known("assignment"); err != nil || a != was && !(u.served && later(was, a)) {
		miss = append(miss, "H5 the model assignment is "+a)
	}
	project, registered, err := LoadRegistration(u.env.StateDir)
	if err != nil {
		return err
	}
	if registered {
		if u.served { // any count is good while it stays
			u.before = u.restarts()
		}
		u.env.Sleep(10 * time.Second)
		miss = append(miss, u.serving(project)...)
	}
	if len(miss) > 0 {
		return fmt.Errorf("health: %s", strings.Join(miss, "; "))
	}
	u.say("healthy: %s serves at %s; run one task to finish checking", u.to.Version, u.env.Images.consoleURL())
	return nil
}

// later is true when now is a later revision than was; "-" is none.
func later(was, now string) bool {
	revision := func(s string) int64 {
		id, digest, _ := strings.Cut(s, " ")
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || digest == "" {
			return 0
		}
		return n
	}
	return was != "" && revision(now) > revision(was)
}
