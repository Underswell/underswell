package installcli

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/hostarch"
)

// identityImage answers p's identity image as name@sha256:digest, building it on this machine when
// the daemon does not have it.
func identityImage(ctx context.Context, std IO, env Env, p provider) (string, error) {
	if _, err := identityKey(hostarch.Here, env.Images, p); err != nil {
		return "", err
	}
	tag := identityTag(env.Images, p)
	id, err := exactImageID(ctx, env, tag)
	if err != nil {
		return "", err
	}
	if id == "" {
		if err := buildIdentity(ctx, std, env, p, tag); err != nil {
			return "", err
		}
		if id, err = exactImageID(ctx, env, tag); err != nil {
			return "", err
		}
	}
	ref := "uw-identity-" + p.Name + "@" + id
	same := false
	if imagePattern.MatchString(ref) {
		got, err := exactImageID(ctx, env, ref)
		if err != nil {
			return "", err
		}
		same = got == id
	}
	if !same {
		return "", errors.New("the daemon does not name the image it built by its digest: turn on its containerd image store, then run the command again")
	}
	return ref, nil
}

// buildIdentity builds p's identity image as tag: the base is pulled by digest when the daemon does
// not have it and is then named on this machine as localBase names it, so the build asks no
// registry for it; the vendor's command line is downloaded by the build itself and refused unless
// it has the pinned SHA-256.
func buildIdentity(ctx context.Context, std IO, env Env, p provider, tag string) error {
	input, err := buildInput(env.Images, p)
	if err != nil {
		return err
	}
	if err := ensureImage(ctx, env, env.Images.Base); err != nil {
		return err
	}
	if _, err := must(ctx, env.Runner, "docker buildx", docker("buildx", "version")); err != nil {
		return fmt.Errorf("%w; next: install the docker buildx plugin (docker-buildx-plugin), then run the command again", err)
	}
	local, _ := localBase(env.Images.Base)
	if _, err := must(ctx, env.Runner, "name the identity base on this machine", docker("tag", env.Images.Base, local)); err != nil {
		return err
	}
	fmt.Fprintln(std.Stdout, "login: building the", p.Name, "identity image on this machine: the vendor's command line", p.Version,
		"is downloaded and checked against its pinned SHA-256; this takes some minutes")
	build := docker("build", "--quiet", "--tag", tag, "-")
	build.Stdin = input
	build = onPlatform(build, hostarch.Here)
	_, err = must(ctx, env.Runner, "build the "+p.Name+" identity image", build)
	return err
}
