package installcli

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// noteLost writes down that the sign-in of a usable record is not in its volume any more, before login prepares the
// volume: a login that is broken off then leaves "needs sign-in", never the date of a session that is gone.
func noteLost(ctx context.Context, env Env, name string, slot int) error {
	s, found, err := loadSession(env.StateDir, name, slot)
	if err != nil || !found || !s.Usable { // one that does not read is told where it is read
		return nil
	}
	why, err := needsSignIn(ctx, env, providerNamed(name), slot)
	if err != nil || why == "" {
		return err
	}
	s.Usable = false
	return saveSession(env.StateDir, s, slot)
}

// login connects one provider: the identity image is built on this machine when it is missing, the
// vendor's own sign-in runs in it on the person's terminal, and the vendor's own status check is
// the proof that the session is usable. The credential goes from the vendor to the session volume:
// this command never sees, prints or stores it.
func login(ctx context.Context, std IO, env Env, name string, slot int) error {
	if name == copilotVendor.Name { // a pasted token and a question: it has no sign-in of the vendor's own
		return copilotLogin(ctx, std, env, slot)
	}
	p := providerNamed(name).inSlot(slot)
	if err := env.Images.Check(); err != nil {
		return err
	}
	if env.Terminal == nil || env.Attach == nil || !env.Terminal() {
		return errors.New("login needs a terminal: the sign-in is yours, in your own browser; run " + loginLine(name, slot) + " in a terminal window")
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
	if err := noteLost(ctx, env, name, slot); err != nil {
		return err
	}
	switch {
	case slot > 1: // a slot volume an older installation lacks (lanes B)
		if err := prepareSlotVolume(ctx, env, p.Volume); err != nil {
			return err
		}
	default: // up makes a slot 1 volume; one that is gone or empty since is prepared again
		if err := prepareIfAbsent(ctx, env, p.Volume); err != nil {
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
