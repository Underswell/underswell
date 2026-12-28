package installcli

import (
	"context"
	"fmt"
)

// upgradeCommand is underswell upgrade. With --check it runs V1 to V8 by the release's own command
// and upgrades nothing: it pulls images and builds identity images, and its checks run containers.
func upgradeCommand(ctx context.Context, std IO, env Env, c Command) error {
	if c.Flag != "--check" {
		return upgrade(ctx, std, env, c)
	}
	if err := refuseProjectless(env); err != nil {
		return stopCheck(err)
	}
	handed, err := handToRelease(env, c.Value, []string{"upgrade", "--check", c.Value})
	if handed || err != nil {
		return stopCheck(err)
	}
	u, err := newCheckRun(ctx, std, env)
	if err != nil {
		return stopCheck(err)
	}
	if err := u.plan(); err != nil {
		return stopCheck(err)
	}
	if err := readyConsole(env, c.Value); err != nil {
		return stopCheck(err)
	}
	if err := u.verify(); err != nil { // it pulls images and runs containers: no word that nothing changed
		return fmt.Errorf("STOP check: %w; nothing was upgraded", err)
	}
	u.say("check: %s can upgrade to %s; nothing was upgraded (images may have been pulled and built)", u.from.Version, version)
	return nil
}

// newCheckRun is the run of the check: a command installed by hand stays where it is, as it is.
func newCheckRun(ctx context.Context, std IO, env Env) (*upgradeRun, error) {
	p, fixable, err := installedRelease(ctx, env)
	if err != nil {
		return nil, err
	}
	u := &upgradeRun{ctx: ctx, std: std, env: env, facts: map[string]string{}}
	if u.from, err = p.side(); err != nil {
		return nil, err
	}
	u.sayWayBack(p, fixable)
	return u, nil
}

// stopCheck is a refusal of the check, nil when there is none.
func stopCheck(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("STOP check: %w; nothing was changed", err)
}
