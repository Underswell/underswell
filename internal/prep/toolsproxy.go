package prep

import (
	"bytes"
	"context"
	"errors"
	"io"

	"underswell/internal/toolchain"
)

// proxyObjects are the names of a tools run's allowlist volume, proxy container and label.
func proxyObjects(id string) (vol, name, label string) {
	return "uw-tools-" + id + "-allow", "uw-tools-" + id + "-proxy", "--label=" + LabelPrep + "=tools-" + id
}

// netObjects are the names of a tools run's internal network and fetcher container.
func netObjects(id string) (net, fetch string) {
	return "uw-tools-" + id + "-net", "uw-tools-" + id + "-fetch"
}

// stopProxy removes every object the run labelled, its fetcher and proxy, its network and its allowlist volume, whatever
// state they are in, with the bounded cleanup of a preparation run (cleanup), which has a context of its own and checks
// that nothing is left: an object that is left is an error.
func (t *Tools) stopProxy(ctx context.Context, id string) error {
	return cleanup(ctx, t.Docker, "tools-"+id)
}

// startProxy creates the allowlist volume with d's hosts alone and the run's internal network, starts the tools proxy on
// it under the alias proxy and on the bridge, and gives the address the fetcher dials: nothing is published on the host.
func (t *Tools) startProxy(ctx context.Context, id string, d toolchain.Dist) (string, error) {
	fail := func(what string) error {
		return errors.New("prep: the tools step of " + d.Tool + " " + d.Version + ": " + what)
	}
	allow, err := ToolsAllowlist(d)
	if err != nil {
		return "", err
	}
	tarball, err := singleFileTar("allowlist", 0o644, allow)
	if err != nil {
		return "", err
	}
	vol, name, label := proxyObjects(id)
	net, _ := netObjects(id)
	fill := []string{"run", "--rm", "-i", "--user=0:0", "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
		"--entrypoint=tar", mount(vol, "/a", "", true), t.CoreImage, "-x", "-C", "/a"}
	for _, s := range []struct {
		in   io.Reader
		args []string
	}{{nil, []string{"volume", "create", label, vol}}, {bytes.NewReader(tarball), fill},
		{nil, []string{"network", "create", "--internal", label, "--label=uw.role=tools-network", net}},
		{nil, []string{"run", "--detach", "--name=" + name, "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=64", "--memory=128m",
			"--memory-swap=128m", "--cpus=0.5", "--init", label, "--label=uw.role=tools-proxy", "--tmpfs=/tmp:rw,nosuid,nodev,size=16m,uid=10003,mode=0700",
			"--user=10003:10003", "--network=" + net, "--network-alias=proxy", mount(vol, "/uw-allow", "", false), t.ProxyImage, "--allowlist", "/uw-allow/allowlist", "--listen", ":3128"}},
		{nil, []string{"network", "connect", "bridge", name}}} {
		if _, res := t.Docker.Run(ctx, s.in, s.args...); res != nil {
			return "", fail("docker " + s.args[0] + " failed")
		}
	}
	return toolsProxyAddr, nil
}
