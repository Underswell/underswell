package installcli

import (
	"context"
	"fmt"
)

// upTrust is the check of up that the running daemon allows every host at insecure-transport: a host it does not allow
// is a warning line, never a stop, and a check that cannot read the settings or the daemon, or that runs past
// probeBound, says so and lets up go on. With no place for daemon.json there is nothing to check.
func upTrust(ctx context.Context, std IO, env Env) {
	if env.DaemonConfig == "" {
		return
	}
	say := func(what string) { fmt.Fprintf(std.Stdout, "warning: %s%s", what, newline) }
	read, cancel := context.WithTimeout(ctx, probeBound)
	res, err := env.Runner.Run(read, trustRun(env.Images, env.User, trustAsk{sub: "list"}))
	cancel()
	if err != nil || res.Exit != 0 {
		say("the image trust settings could not be read, so the running daemon was not checked against them")
		return
	}
	running, err := daemonRunning(ctx, env)
	if err != nil {
		say(daemonUnread)
		return
	}
	warnRefused(std, trustedInsecure(res.Stdout), running)
}
