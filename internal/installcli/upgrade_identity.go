package installcli

import (
	"fmt"
	"time"
)

// identities is V5: for each login record of a usable session (both slots), this release's identity image, and the
// proxy image built here, are built when the daemon lacks them, and the vendor's status check passes in it with the
// session volume. The login record is not changed: the images go into the journal until the switch.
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
			// Asked first: a lost session is not fetched for, built or mounted.
			take, why, err := slotAnswer(u.ctx, u.env, p, slot, false)
			if err != nil {
				return err
			}
			if !take {
				u.say("identity: %s %s", loginRecord(p.Name, slot), why)
				continue
			}
			image, err := identityImage(u.ctx, u.std, u.env, p)
			if err != nil {
				return fmt.Errorf("the %s identity image could not be built: %w", p.Name, err)
			}
			q := p.inSlot(slot)
			proxy := q.proxy(u.env.Images)
			if len(p.Allowlist) > 0 {
				if err := ensureImage(u.ctx, u.env, proxy); err != nil {
					return err
				}
				if proxy, err = localProxy(u.ctx, u.env, p); err != nil {
					return fmt.Errorf("the %s proxy image could not be built: %w", p.Name, err)
				}
				if err := u.fact("proxy-"+loginRecord(p.Name, slot), proxy); err != nil {
					return err
				}
			}
			if p.Name == copilotVendor.Name { // the vendor has no status check: the volume and the record decide
				u.say("identity: %s, the sign-in in %s holds for %s", loginRecord(p.Name, slot), q.Volume, image)
				if err := u.checked(loginRecord(p.Name, slot), image); err != nil {
					return err
				}
				continue
			}
			done, err := openProxy(u.ctx, u.std, u.env, proxy)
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
			if err := u.checked(loginRecord(p.Name, slot), image); err != nil {
				return err
			}
		}
	}
	return nil
}

// checked records the identity image in which a record's session was found usable, and when.
func (u *upgradeRun) checked(record, image string) error {
	if err := u.fact("checked-"+record, u.env.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return u.fact("identity-"+record, image)
}
