package installcli

// stopForRollback is R3. Drained: D1 (no attempt container), the stop of the application and the
// delivery with the server's close waits, and D2's drain check from the newer release's application
// image. --broken, only when the newer release cannot serve: the stop at once and its cost said; an
// attempt without its judgement stays without one.
func (u *upgradeRun) stopForRollback() error {
	broken := u.known("mode") == "broken"
	if !broken {
		if err := u.noAttempt(); err != nil {
			return err
		}
	}
	if _, registered, err := LoadRegistration(u.env.StateDir); err != nil {
		return err
	} else if registered {
		text, err := composition(u.env)
		if err != nil {
			return err
		}
		grace := stopGrace
		if broken {
			grace = "0"
		}
		if err := u.changing(); err != nil {
			return err
		}
		if _, err := must(u.ctx, u.env.Runner, "stop the application", composeCmd(text, "stop", "--timeout", grace, "app", deliverService)); err != nil {
			return err
		}
	}
	if broken {
		u.say("stopped at once (--broken): an attempt without its judgement stays without one")
		return u.changing()
	}
	if err := u.noJob(); err != nil {
		return err
	}
	p, err := readPlaced(releaseDir(u.env, u.from.Version))
	if err != nil {
		return err
	}
	if err := u.drainCheck(u.from.Images[2], u.to.Images[2], p.Text["WORKFLOW"]); err != nil {
		return err
	}
	return u.changing() // no project is registered: the restore is the first change
}

// changing is written directly before the first real change: from there on the open rollback keeps its mode.
func (u *upgradeRun) changing() error {
	if u.known("unchanged") != "yes" {
		return nil
	}
	return u.fact("unchanged", "no")
}
