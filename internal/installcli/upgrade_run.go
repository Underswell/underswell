package installcli

import (
	"context"
	"fmt"
)

// upgradeRun is one run of underswell upgrade by the new release's command: the release it upgrades
// from, its own, the database's version when it began, and the journal, nil until the run opens it.
type upgradeRun struct {
	ctx      context.Context
	std      IO
	env      Env
	from, to ReleaseSide
	n        int
	id       string // FROM-to-TO-STAMP, the upgrade's ID
	j        *Journal
	facts    map[string]string // what the steps found before the journal was open
	served   bool              // the run goes on after its start: the application was in use meanwhile
	reapply  bool              // the run goes on in or after its migration: an apply of an earlier run may live
	pending  bool              // a refusal that leaves such an apply possibly working
	before   string            // of a resumed health: the restart count and id before the wait
	legacy   map[string]string // a rollback: the release it goes back to lists these language profile images by name (older layout)
}

// newUpgradeRun reads the placed release from, the side the run upgrades from.
func newUpgradeRun(ctx context.Context, std IO, env Env, from string) (*upgradeRun, error) {
	u := &upgradeRun{ctx: ctx, std: std, env: env, facts: map[string]string{}}
	p, err := readPlaced(releaseDir(env, from))
	if err != nil {
		return nil, err
	}
	u.from, err = p.side()
	return u, err
}

// say prints one line of the run.
func (u *upgradeRun) say(format string, a ...any) { fmt.Fprintf(u.std.Stdout, format+newline, a...) }

// fact records one fact of the run: in the journal when it is open, else until it is.
func (u *upgradeRun) fact(key, value string) error {
	if u.j == nil {
		u.facts[key] = value
		return nil
	}
	return u.j.Fact(u.env.StateDir, key, value)
}

// known is a recorded fact.
func (u *upgradeRun) known(key string) string {
	if u.j != nil {
		return u.j.Facts[key]
	}
	return u.facts[key]
}
