package installcli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// daemonInsecure is the insecure registries the running daemon reports: the names of its index configurations
// that are not secure (docker info, RegistryConfig.IndexConfigs).
func daemonInsecure(text string) ([]string, error) {
	var configs map[string]struct{ Secure bool }
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &configs); err != nil {
		return nil, errors.New("docker info did not answer the registry configurations as expected")
	}
	var hosts []string
	for name, c := range configs {
		if !c.Secure {
			hosts = append(hosts, name)
		}
	}
	slices.Sort(hosts)
	return hosts, nil
}

// trustRunning says whether the running daemon allows the hosts daemon.json lists, and warns of each host at
// insecure-transport (want) that it does not allow; a daemon that cannot be read is one warning line, never an error.
func trustRunning(ctx context.Context, std IO, env Env, listed, want []string) error {
	running, err := daemonRunning(ctx, env)
	if err != nil {
		fmt.Fprintf(std.Stdout, "warning: %s%s", daemonUnread, newline)
		return nil
	}
	if !slices.Equal(running, listed) {
		fmt.Fprintf(std.Stdout, "the running daemon allows %s, daemon.json lists %s: restart it (underswell down, systemctl --user restart docker, underswell up)%s",
			strings.Join(running, " "), strings.Join(listed, " "), newline)
	}
	warnRefused(std, want, running)
	return nil
}
