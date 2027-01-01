package installcli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
)

// runtimes puts into the journal what the upgrade will start: what serves, in its order, then what is
// signed in. One that serves and has no checked image of this release is refused.
func (u *upgradeRun) runtimes() error {
	args, err := runningArgs(u.ctx, u.env)
	if err != nil {
		return err
	}
	serving, err := servingRuntimes(args, u.env.Images)
	if err != nil {
		return err
	}
	var names []string
	for _, c := range serving {
		if u.known("identity-"+c.Name) == "" {
			take, why, err := slotAnswer(u.ctx, u.env, providerNamed(c.Name), 1, true)
			if err != nil {
				return err
			}
			if !take { // it does not stop the others
				u.say("runtimes: %s %s", c.Name, why)
				continue
			}
			return fmt.Errorf("%s serves now and has no usable login record: underswell login %s first", c.Name, c.Name)
		}
		names = append(names, c.Name)
	}
	for _, name := range startOrder() {
		if u.known("identity-"+name) != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	return u.fact("runtimes", strings.Join(names, ","))
}

// selected is the table that the upgrade starts with: the journal's names and digests alone. Without
// them, the records' own.
func (u *upgradeRun) selected() (Images, error) {
	// Neither one that the check did not find usable nor one that needs a sign-in by now is taken from its record.
	out, err := leftOut(u.ctx, IO{Stdout: io.Discard}, u.env)
	if err != nil {
		return u.env.Images, err
	}
	for _, p := range providers {
		if u.known("identity-"+p.Name) == "" {
			out = append(out, p.Name)
		}
	}
	m, err := withSessions(u.env.Images, u.env.StateDir, out...)
	if err != nil || u.known("runtimes") == "" {
		return m, err
	}
	var chosen []Connected
	for _, name := range strings.Split(u.known("runtimes"), ",") {
		// Not one that is lost, or whose record no longer says usable: withSessions has neither.
		if m.Primary.Name != name && !slices.ContainsFunc(m.extras(), func(c Connected) bool { return c.Name == name }) {
			continue
		}
		proxy := u.known("proxy-" + name)
		if proxy == "" {
			proxy = providerNamed(name).proxy(m)
		}
		chosen = append(chosen, Connected{name, u.known("identity-" + name), proxy})
	}
	if len(chosen) > 0 {
		m.Primary, m.Extras = chosen[0], chosen[1:]
	}
	return m, nil
}

// built is a selection made before the images were built, with the digests that were built since.
func (u *upgradeRun) built(m Images) Images {
	m.Extras = slices.Clone(m.extras())
	all := []*Connected{&m.Primary}
	for i := range m.Extras {
		all = append(all, &m.Extras[i])
	}
	for _, c := range all {
		if id := u.known("identity-" + c.Name); c.Name != "" && id != "" {
			c.Identity = id
		}
		if proxy := u.known("proxy-" + c.Name); c.Name != "" && proxy != "" {
			c.Proxy = proxy
		}
	}
	return m
}

// takeUp makes what a cut upgrade's journal starts true again: an image gone since is built again,
// a lost session is told, and after the start an application that does not run the journal's
// selection, or none, is started with it.
func (u *upgradeRun) takeUp() error {
	done := slices.Index(upgradePhases, u.j.Done)
	for _, name := range strings.FieldsFunc(u.known("runtimes"), func(r rune) bool { return r == ',' }) {
		p := providerNamed(name)
		take, _, err := slotAnswer(u.ctx, u.env, p, 1, false)
		if err != nil {
			return err
		}
		if !take { // nothing is fetched or built for it
			u.say("the session of %s is lost; next, after the upgrade: underswell login %s", name, name)
			continue
		}
		if err := u.again("identity-"+name, p, identityImage); err != nil {
			return err
		}
		if len(p.Allowlist) > 0 {
			build := func(ctx context.Context, _ IO, env Env, p provider) (string, error) {
				if err := ensureImage(ctx, env, p.proxy(env.Images)); err != nil { // the base may be gone too
					return "", err
				}
				return localProxy(ctx, env, p)
			}
			if err := u.again("proxy-"+name, p, build); err != nil {
				return err
			}
		}
	}
	if done >= slices.Index(upgradePhases, "switched") {
		if err := saveIdentities(u.ctx, u.env, u.j.Facts); err != nil {
			return err
		}
	}
	if done < slices.Index(upgradePhases, "started") {
		return nil
	}
	return u.activate()
}

// again builds the image of the fact key when the daemon no longer holds it, and records the new digest.
func (u *upgradeRun) again(key string, p provider, build func(context.Context, IO, Env, provider) (string, error)) error {
	id, err := exactImageID(u.ctx, u.env, u.known(key))
	if err != nil || id != "" {
		return err
	}
	ref, err := build(u.ctx, u.std, u.env, p)
	if err != nil {
		return err
	}
	return u.fact(key, ref)
}

// activate starts the application again when it does not run what the journal selects.
func (u *upgradeRun) activate() error {
	project, registered, err := LoadRegistration(u.env.StateDir)
	if err != nil || !registered {
		return err
	}
	if err := switchConsole(u.std, &u.env, u.to.Version); err != nil {
		return err
	}
	if u.env.Images, err = u.selected(); err != nil {
		return err
	}
	text, err := Compose(u.env.Images, u.env.Socket, &project)
	if err != nil {
		return err
	}
	args, err := runningArgs(u.ctx, u.env)
	if err != nil {
		return err
	}
	if slices.Equal(args, serviceCommand(text, "app")) {
		if up, err := serves(u.ctx, u.env, true); err != nil || up {
			return err
		}
	}
	u.served = true
	return u.start()
}
