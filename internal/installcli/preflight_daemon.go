package installcli

import (
	"context"
	"strconv"
	"strings"
)

// The compose plugin floor: the first release line this build was written against.
const (
	composeMajor = 2
	composeMinor = 20
)

const (
	rootlessGuide = "https://docs.docker.com/engine/security/rootless/"
	composeGuide  = "https://docs.docker.com/compose/install/linux/"
)

// checkRootless: the daemon answers and runs rootless (the account's own rootless daemon).
func checkRootless(ctx context.Context, env Env) Finding {
	const name = "rootless"
	remedy := hostRemedy(env.DockerHost, env.Rootless)
	if env.Socket == "" {
		return stop(name, "DOCKER_HOST is "+strconv.Quote(env.DockerHost)+", which is not a unix socket", "use the rootless daemon"+remedy)
	}
	res, err := env.Runner.Run(ctx, docker("info", "--format", "{{json .SecurityOptions}}"))
	switch {
	case err != nil:
		return stop(name, "docker could not be run", "install Docker Engine with its rootless mode: "+rootlessGuide)
	case res.Exit != 0:
		return stop(name, "no daemon answers at unix://"+env.Socket, "start the rootless daemon (systemctl --user start docker)"+remedy)
	case !strings.Contains(res.Stdout, "name=rootless"):
		return stop(name, "the daemon at unix://"+env.Socket+" is not rootless", "set up the rootless daemon ("+rootlessGuide+")"+remedy)
	}
	return passed(name, "the daemon is rootless")
}

// checkCompose: the compose plugin is there and not older than the floor.
func checkCompose(ctx context.Context, env Env) Finding {
	const name = "compose"
	floor := strconv.Itoa(composeMajor) + "." + strconv.Itoa(composeMinor)
	next := "install the Docker compose plugin " + floor + " or newer: " + composeGuide
	res, err := env.Runner.Run(ctx, docker("compose", "version", "--short"))
	if err != nil || res.Exit != 0 {
		return stop(name, "the compose plugin is not installed", next)
	}
	version := strings.TrimSpace(res.Stdout)
	major, minor, ok := majorMinor(version)
	if !ok {
		return stop(name, "the compose plugin's version "+strconv.Quote(version)+" cannot be read", next)
	}
	if major < composeMajor || major == composeMajor && minor < composeMinor {
		return stop(name, "the compose plugin is "+version+", older than "+floor, next)
	}
	return passed(name, "the compose plugin is "+version)
}

// majorMinor reads the first two numbers of a version such as 2.24.5 or v2.24.5-desktop.1.
func majorMinor(version string) (int, int, bool) {
	parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if len(parts) < 2 {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return major, minor, err1 == nil && err2 == nil
}
