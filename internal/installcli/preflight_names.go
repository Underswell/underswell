package installcli

import (
	"context"
	"errors"
)

// probeName is the name a container must resolve: the registry of this build's images.
const probeName = "ghcr.io"

// checkNames: a container of this daemon resolves names. A rootless daemon inside a guest whose own
// network is 10.0.2.0/24 loses its resolver. The probe runs in the application image, so the daemon
// must hold it first: an image that cannot be pulled, or a probe that does not start (docker's exit
// 125 and above), is not a resolver's failure.
func checkNames(ctx context.Context, env Env) Finding {
	const name = "names"
	if err := ensureImage(ctx, env, env.Images.App); err != nil {
		var asked inspectFailed
		if errors.As(err, &asked) {
			return stop(name, "the application image could not be inspected: "+err.Error(), "run docker info and repair what it reports")
		}
		return stop(name, "the application image is not on this machine: "+err.Error(),
			"check the network and that the registry serves the image, then run the command again")
	}
	res, err := env.Runner.Run(ctx, docker("run", "--rm", "--entrypoint=getent", env.Images.App, "hosts", probeName))
	if err == nil && res.Exit == 0 {
		return passed(name, "containers resolve "+probeName)
	}
	if err != nil || res.Exit >= 125 {
		return stop(name, "the probe container did not start: "+lastLine(res.Stderr), "run docker info and repair what it reports")
	}
	return stop(name, "a container cannot resolve "+probeName,
		"give the daemon a resolver: set dns in ~/.config/docker/daemon.json and restart it (a guest network 10.0.2.0/24 collides with the rootless daemon's own)")
}

// inspectFailed is the error of an inspection that did not answer as the daemon does for an image it lacks: the daemon
// was asked and did not say the image is absent, so no pull followed.
type inspectFailed struct{ err error }

func (e inspectFailed) Error() string { return e.err.Error() }
func (e inspectFailed) Unwrap() error { return e.err }

// ensureImage pulls image only when the daemon says it does not have it; an inspection that fails otherwise is an
// inspectFailed error and nothing is pulled.
func ensureImage(ctx context.Context, env Env, image string) error {
	res, err := env.Runner.Run(ctx, docker("image", "inspect", "--format", "{{.Id}}", image))
	if err != nil {
		return inspectFailed{err}
	}
	present, err := inspectPresence("image", image, res)
	if err != nil {
		return inspectFailed{err}
	}
	if present {
		return nil
	}
	_, err = must(ctx, env.Runner, "pull "+image, docker("pull", image))
	return err
}
