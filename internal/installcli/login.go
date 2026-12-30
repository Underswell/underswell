package installcli

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// login connects one provider: the identity image is built on this machine when it is missing, the
// vendor's own sign-in runs in it on the person's terminal, and the vendor's own status check is
// the proof that the session is usable. The credential goes from the vendor to the session volume:
// this command never sees, prints or stores it.
func login(ctx context.Context, std IO, env Env, name string, slot int) error {
	p := providerNamed(name).inSlot(slot)
	if err := env.Images.Check(); err != nil {
		return err
	}
	if env.Terminal == nil || env.Attach == nil || !env.Terminal() {
		return errors.New("login needs a terminal: the sign-in is yours, in your own browser; run " + loginLine(name, slot) + " in a terminal window")
	}
	if err := thirdLeavesOut(env.StateDir, name, slot); err != nil {
		return err
	}
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	if done, err := installed(ctx, env); err != nil {
		return err
	} else if !done {
		return errors.New("the installation is not finished: run underswell up first")
	}
	if err := ensureImage(ctx, env, p.proxy(env.Images)); err != nil {
		return err
	}
	image, err := identityImage(ctx, std, env, p)
	if err != nil {
		return err
	}
	proxy, err := localProxy(ctx, env, p)
	if err != nil {
		return err
	}
	switch {
	case slot > 1: // a slot volume an older installation lacks (lanes B)
		if err := prepareSlotVolume(ctx, env, p.Volume); err != nil {
			return err
		}
	case p.Name == "opencode": // up makes its slot 1 volume; one the owner removed to replace the key is made again
		if err := prepareIfAbsent(ctx, env, p.Volume); err != nil {
			return err
		}
	default: // the slot 1 volume of claude and codex: only one an interrupted preparation left marked is prepared; no other command runs
		if err := prepareIfPending(ctx, env, p.Volume); err != nil {
			return err
		}
	}
	usable, err := signIn(ctx, std, env, p, image, proxy)
	if err != nil {
		return err
	}
	record := Session{Provider: name, Image: image, Checked: time.Now().UTC().Format(time.RFC3339), Usable: usable}
	if len(p.Allowlist) > 0 {
		record.Proxy = proxy
	}
	if err := saveSession(env.StateDir, record, slot); err != nil {
		return err
	}
	if !usable {
		// The page must not keep the tick of a session that is not usable any more.
		if _, registered, err := LoadRegistration(env.StateDir); err == nil && !registered && slot <= 1 {
			refreshPage(ctx, std, env)
		}
		return errors.New("the " + name + " session is not usable: the vendor's status check did not pass; run " + loginLine(name, slot) + " again")
	}
	fmt.Fprintln(std.Stdout, "connected:", name+": the vendor's status check passed; the session is in the volume", p.Volume)
	if slot > 1 { // nothing to restart: the server uses this slot only when it runs with --slots 2
		return nil
	}
	return restartWith(ctx, std, env)
}
