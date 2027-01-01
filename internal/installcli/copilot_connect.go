package installcli

import (
	"context"
	"errors"
)

// copilotLogin signs a Copilot slot in: this release's images are built first, then copilotSignIn with the
// real question, and the application starts again. No command reaches it yet: the name is in no table.
func copilotLogin(ctx context.Context, std IO, env Env, slot int) error {
	p := copilotVendor.inSlot(slot)
	if err := env.Images.Check(); err != nil {
		return err
	}
	if env.Terminal == nil || env.Attach == nil || !env.Terminal() {
		return errors.New("login needs a terminal: the token is pasted there; run " + loginLine(p.Name, slot) + " in a terminal window")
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
	s := Session{Provider: p.Name, Image: image, Proxy: proxy}
	if err := copilotSignIn(ctx, std, env, slot, s, copilotQuestion(std, env, slot, s)); err != nil {
		return err
	}
	if slot > 1 { // nothing to restart: as login
		return nil
	}
	return restartWith(ctx, std, env)
}
