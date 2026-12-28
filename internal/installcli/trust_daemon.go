package installcli

import (
	"fmt"
	"slices"

	"underswell/internal/imagetrust"
)

// restartLine is what the account does for the daemon to read daemon.json again.
const restartLine = "the daemon reads it at its start: underswell down, systemctl --user restart docker, underswell up"

// trustDaemon makes daemon.json agree with the change just recorded for the host, touching only hosts underswell
// listed itself (managedRecord): a host at insecure-transport is listed and recorded as managed unless it was listed
// before; a lower level or an untrust takes out a managed host only. A host listed by hand is never removed.
func trustDaemon(std IO, env Env, a trustAsk) error {
	if env.DaemonConfig == "" {
		return nil
	}
	fail := func(err error) error {
		return fmt.Errorf("the setting is recorded but daemon.json was not changed: %w", err)
	}
	managed, err := loadManaged(env.StateDir)
	if err != nil {
		return fail(err)
	}
	listed, err := listedHosts(env.DaemonConfig)
	if err != nil {
		return fail(err)
	}
	mine, there := slices.Contains(managed, a.host), slices.Contains(listed, a.host)
	on := a.level == imagetrust.InsecureTransport
	say := func(format string, v ...any) { fmt.Fprintf(std.Stdout, format+newline, v...) }
	switch {
	case on && there && !mine:
		say("daemon.json lists %s by hand, not managed: left as it is", a.host)
	case on && !there:
		if _, err := setInsecure(env.DaemonConfig, a.host, true); err != nil {
			return fail(err)
		}
		if err := setManaged(env.StateDir, a.host, true); err != nil {
			return fail(err)
		}
		say("daemon.json now lists %s; %s", a.host, restartLine)
	case !on && mine:
		if _, err := setInsecure(env.DaemonConfig, a.host, false); err != nil {
			return fail(err)
		}
		if err := setManaged(env.StateDir, a.host, false); err != nil {
			return fail(err)
		}
		say("daemon.json no longer lists %s; %s", a.host, restartLine)
	case !on && there:
		say("daemon.json lists %s by hand, not managed: left alone", a.host)
	}
	return nil
}
