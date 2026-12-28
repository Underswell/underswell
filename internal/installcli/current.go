package installcli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// currentVersion is the installed release: release.json's current one, else the release the link
// names. A command install.sh placed as a file, before releases were placed, is moved into its
// release folder first (bootstrap).
func currentVersion(ctx context.Context, env Env) (string, error) {
	if r, found, err := LoadRelease(env.StateDir); err != nil || found {
		return r.Current.Version, err
	}
	if fi, err := os.Lstat(env.Link); err == nil && fi.Mode().IsRegular() {
		if err := bootstrap(ctx, env); err != nil {
			return "", err
		}
	}
	return linkedVersion(env)
}

// releaseByHand is the release of a command installed by hand, as bootstrap would place it, written into a folder
// that is removed again: nothing of the installation changes. Not by hand is (nil, nil).
func releaseByHand(ctx context.Context, env Env) (*placed, error) {
	if _, found, err := LoadRelease(env.StateDir); err != nil || found {
		return nil, err
	}
	if fi, err := os.Lstat(env.Link); err != nil || !fi.Mode().IsRegular() {
		return nil, nil
	}
	tmp, err := os.MkdirTemp("", "underswell-check-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	env.placeIn = tmp
	if err := bootstrap(ctx, env); err != nil {
		return nil, err
	}
	p, err := readPlaced(tmp)
	return &p, err
}

// installedRelease is what the installed release says of itself, read without a write. fixable says that the
// install.sh of that release can still place its files: the command is a file and no release folder is there.
func installedRelease(ctx context.Context, env Env) (p placed, fixable bool, err error) {
	byHand, err := releaseByHand(ctx, env)
	if err != nil {
		return p, false, err
	}
	if byHand != nil {
		_, err := os.Lstat(releaseDir(env, byHand.Text["VERSION"]))
		return *byHand, errors.Is(err, fs.ErrNotExist), nil
	}
	v, err := currentVersion(ctx, env) // not by hand: it writes nothing
	if err != nil {
		return p, false, err
	}
	p, err = readPlaced(releaseDir(env, v))
	return p, false, err
}

// sayWayBack says, before an upgrade writes anything, that a command installed by hand did not tell what its
// release can read, so a rollback to it may be refused.
func (u *upgradeRun) sayWayBack(p placed, fixable bool) {
	untold := slices.DeleteFunc(slices.Clone(releaseFacts), func(key string) bool { return p.Text[key] == "yes" })
	if p.Text["BOOTSTRAP"] != "yes" || len(untold) == 0 {
		return
	}
	v := p.Text["VERSION"]
	u.say("warning: there may be no way back to %s: it was installed by hand and did not tell %s, so underswell rollback "+
		"may be refused while this installation holds work of the open mode or a cut history", v, strings.Join(untold, ", "))
	if fixable {
		u.say("to keep the way back, run the install.sh of %s before underswell upgrade (it only places its files)", v)
	}
}
