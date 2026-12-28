package installcli

import (
	"context"
	"fmt"
	"strings"
)

// Dynamic sandbox slice 2: the package sources' credential files live in their own volume, uw-source-secrets,
// read-write only in the application container and in uw-auth's one-shot container, at sourcesDir; uw-secrets stays
// read-only everywhere it was. up creates it with the others and init.sh gives it mode 0700; an upgrade creates it
// on an installation made before it. Nothing of Underswell removes it, as uw-secrets.

// prepareMissingVolume creates a volume this release lists that an older installation lacks: a session volume or
// the source-secrets volume, each prepared. Any other missing volume means the installation is not whole.
func prepareMissingVolume(ctx context.Context, env Env, v string) error {
	switch {
	case v == recordVolume:
		return ensureMachinesVolume(ctx, env)
	case v == sourceVolume:
		return prepareSourceVolume(ctx, env)
	case strings.Contains(v, "-session"):
		return prepareSlotVolume(ctx, env, v)
	}
	return fmt.Errorf("the volume %s is missing: this installation is not whole", v)
}

// prepareSourceVolume creates the source-secrets volume and gives it mode 0700, as init.sh does for a new
// installation: no network, nothing else mounted.
func prepareSourceVolume(ctx context.Context, env Env) error {
	if _, err := must(ctx, env.Runner, "create the volume "+sourceVolume, docker("volume", "create", sourceVolume)); err != nil {
		return err
	}
	_, err := must(ctx, env.Runner, "prepare the volume "+sourceVolume, docker("run", "--rm", "--network=none",
		"--volume="+sourceVolume+":"+sourcesDir, "--entrypoint=sh", env.Images.App, "-c", "chmod 700 "+sourcesDir))
	return err
}
