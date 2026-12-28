package installcli

import "fmt"

// identities is V5: for each login record of a usable session (both slots), this release's identity
// image is built when the daemon lacks it, and the vendor's status check passes in it with the
// session volume. The login record is not changed: the image goes into the journal until the switch.
func (u *upgradeRun) identities() error {
	for _, p := range providers {
		for slot := 1; slot <= 2; slot++ {
			s, found, err := loadSession(u.env.StateDir, p.Name, slot)
			if err != nil {
				return err
			}
			if !found || !s.Usable {
				continue
			}
			if len(p.Allowlist) > 0 { // its proxy image is built by the login
				u.say("identity: %s is not rebuilt by an upgrade; after it run %s (nothing is typed)", loginRecord(p.Name, slot), loginLine(p.Name, slot))
				continue
			}
			image, err := identityImage(u.ctx, u.std, u.env, p)
			if err != nil {
				return fmt.Errorf("the %s identity image could not be built: %w", p.Name, err)
			}
			q := p.inSlot(slot)
			done, err := openProxy(u.ctx, u.std, u.env, q.proxy(u.env.Images))
			if err != nil {
				return err
			}
			usable, err := statusCheck(u.ctx, u.env, q, image)
			done()
			if err != nil {
				return err
			}
			if !usable {
				return fmt.Errorf("the session is not usable in %s: %s first", image, loginLine(p.Name, slot))
			}
			u.say("identity: %s, the session of %s is usable in %s", loginRecord(p.Name, slot), q.Volume, image)
			if err := u.fact("identity-"+loginRecord(p.Name, slot), image); err != nil {
				return err
			}
		}
	}
	return nil
}
