package prep

import (
	"errors"
	"reflect"
	"strings"

	"underswell/internal/toolchain"
)

// archiveOf is the archive kind of d, the end of its URL after the version, provided the distribution of that kind is d
// itself: the fetcher builds its distribution from the tool, the version and the archive kind alone.
func archiveOf(d toolchain.Dist) (string, error) {
	_, a, ok := strings.Cut(d.URL, "-"+d.Version+"-")
	got, err := toolchain.Distribution(d.Tool, d.Version, a)
	if !ok || err != nil || !reflect.DeepEqual(got, d) {
		return "", toolError(d, errors.New("not a distribution the fetcher builds from its name"))
	}
	return a, nil
}

// fetchArgs run the tools fetcher: the core image's uw-prep fetch-tool as its own user, on the run's internal network
// alone (the tools proxy is the one thing it reaches there), read-only, with no capability, mount, environment or
// published port, its archive going out on standard output.
func (t *Tools) fetchArgs(id string, d toolchain.Dist) ([]string, error) {
	a, err := archiveOf(d)
	if err != nil {
		return nil, err
	}
	_, _, label := proxyObjects(id)
	net, name := netObjects(id)
	return []string{"run", "--rm", "--name=" + name, "--network=" + net, "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
		"--pids-limit=64", "--memory=256m", "--memory-swap=256m", "--cpus=1", "--init", "--user=10002:10100", label, "--label=uw.role=tools-fetch",
		"--entrypoint=/usr/local/bin/uw-prep", t.CoreImage, "fetch-tool", d.Tool, d.Version, a}, nil
}
