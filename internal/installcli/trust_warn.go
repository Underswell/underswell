package installcli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// probeBound is the deadline of each probe of the trust warnings: a stalled docker info or settings read ends in a
// warning and never holds up or stops a command. A variable, so that a proof can shorten it.
var probeBound = 5 * time.Second

// daemonUnread is the warning for a daemon that cannot be read in time or at all.
const daemonUnread = "the running daemon could not be read, so it was not checked against the image trust settings"

// daemonRunning is the insecure registries the running daemon reports (docker info), read within probeBound.
func daemonRunning(ctx context.Context, env Env) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeBound)
	defer cancel()
	res, err := env.Runner.Run(ctx, docker("info", "--format", "{{json .RegistryConfig.IndexConfigs}}"))
	if err != nil || res.Exit != 0 {
		return nil, errors.New("docker info could not be read")
	}
	return daemonInsecure(res.Stdout)
}

// refusedHosts are the hosts at insecure-transport that the running daemon does not allow, in the order of want: a
// pull from one of them fails until the daemon reads daemon.json again. A host the daemon allows that no setting names
// is not one of them (the list reports it).
func refusedHosts(want, running []string) []string {
	var refused []string
	for _, h := range want {
		if !slices.Contains(running, h) {
			refused = append(refused, h)
		}
	}
	return refused
}

// warnRefused prints one warning line for each refused host: a warning, never a stop.
func warnRefused(std IO, want, running []string) {
	for _, h := range refusedHosts(want, running) {
		fmt.Fprintf(std.Stdout, "warning: the running daemon does not allow %s, which is at insecure-transport: a pull from it fails; %s%s", h, restartLine, newline)
	}
}
