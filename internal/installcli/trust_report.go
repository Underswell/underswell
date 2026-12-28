package installcli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/imagetrust"
)

// trustedInsecure is the hosts of an images-list output at insecure-transport: a line is the host, level and the level.
func trustedInsecure(list string) []string {
	var hosts []string
	for _, line := range strings.Split(list, newline) {
		if w := strings.Fields(line); len(w) > 2 && w[1] == "level" && w[2] == imagetrust.InsecureTransport {
			hosts = append(hosts, w[0])
		}
	}
	return hosts
}

// trustReport says where daemon.json and the running daemon differ from the hosts at insecure-transport. A host listed
// by hand is reported as such and never changed; a host underswell listed that no setting names now is reported too.
func trustReport(ctx context.Context, std IO, env Env, list string) error {
	if env.DaemonConfig == "" {
		return nil
	}
	listed, err := listedHosts(env.DaemonConfig)
	if err != nil {
		return err
	}
	managed, err := loadManaged(env.StateDir)
	if err != nil {
		return err
	}
	say := func(format string, a ...any) { fmt.Fprintf(std.Stdout, format+newline, a...) }
	want := trustedInsecure(list)
	for _, h := range want {
		switch {
		case !slices.Contains(listed, h):
			say("daemon.json does not list %s, which is at insecure-transport: underswell images trust %s --insecure-transport lists it", h, h)
		case !slices.Contains(managed, h):
			say("daemon.json lists %s by hand, not managed", h)
		}
	}
	for _, h := range listed {
		switch {
		case slices.Contains(want, h):
		case slices.Contains(managed, h):
			say("daemon.json lists %s, which underswell listed and no setting names now: underswell images untrust %s takes it out", h, h)
		default:
			say("daemon.json lists %s by hand, not managed: left alone", h)
		}
	}
	return trustRunning(ctx, std, env, listed, want)
}
