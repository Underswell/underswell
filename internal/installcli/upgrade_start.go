package installcli

import "time"

// start is S2: the composition of this release from the login records as switched, the forwarder and
// the database (recreated only when their image changed) and the wait for the database, the session and
// source-secrets volumes this release lists that the machine lacks, then the application and the delivery watch anew.
func (u *upgradeRun) start() error {
	if err := switchConsole(u.std, &u.env, u.to.Version); err != nil {
		return err
	}
	var err error
	if u.env.Images, err = u.selected(); err != nil {
		return err
	}
	if err := startDatabase(u.ctx, u.env); err != nil {
		return err
	}
	for _, v := range volumes {
		res, err := u.env.Runner.Run(u.ctx, docker("volume", "inspect", "--format", "{{.Name}}", v))
		if err != nil {
			return err
		}
		if present, err := inspectPresence("volume", v, res); err != nil {
			return err
		} else if present {
			continue
		}
		// What is lost is written down first: a cut after the volume is made must not find the record usable.
		if err := forgetSignIn(u.env, v); err != nil {
			return err
		}
		if err := prepareMissingVolume(u.ctx, u.env, v); err != nil {
			return err
		}
		u.say("volume: %s created", v)
	}
	// A preparation of the machines' volume that was cut left it there: it is done again, after every inspection.
	if err := ensureMachinesVolume(u.ctx, u.env); err != nil {
		return err
	}
	if err := u.fact("started", u.env.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	project, registered, err := LoadRegistration(u.env.StateDir)
	if err != nil || !registered {
		return err
	}
	return startApp(u.ctx, u.std, u.env, project)
}

// forgetSignIn writes the record of a session volume that was made anew as not usable: nothing is signed in there.
func forgetSignIn(env Env, volume string) error {
	for _, p := range providers {
		for slot := 1; slot <= 2; slot++ {
			if p.inSlot(slot).Volume != volume {
				continue
			}
			s, found, err := loadSession(env.StateDir, p.Name, slot)
			if err != nil || !found || !s.Usable { // one that does not read is told where it is read
				return nil
			}
			s.Usable = false
			return saveSession(env.StateDir, s, slot)
		}
	}
	return nil
}
