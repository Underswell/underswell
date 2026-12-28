package installcli

import (
	"fmt"
	"strings"
)

// drainAndStop is D1: before anything stops, no attempt container; then the application and the delivery watch stop
// (the database and the forwarder keep running for the dump and the migration), and D2's drain check runs from the new
// application image.
func (u *upgradeRun) drainAndStop() error {
	if err := u.noAttempt(); err != nil {
		return err
	}
	if _, registered, err := LoadRegistration(u.env.StateDir); err != nil {
		return err
	} else if registered {
		text, err := composition(u.env)
		if err != nil {
			return err
		}
		if _, err := must(u.ctx, u.env.Runner, "stop the application", composeCmd(text, "stop", "--timeout", stopGrace, "app", deliverService)); err != nil {
			return err
		}
		u.say("stopped: the application and the delivery; the database and the forwarder run")
	}
	// Once more: the console could start a job until the application stopped.
	if err := u.noJob(); err != nil {
		return err
	}
	if err := u.drainCheck(u.env.Images.App, u.from.Images[2], u.workflow()); err != nil {
		return err
	}
	res, err := must(u.ctx, u.env.Runner, "list the transfer volumes", docker("volume", "ls", "--format", "{{.Name}}", "--filter", "name=transfer"))
	for _, name := range strings.Fields(res.Stdout) {
		u.say("leftover: the volume %s is kept; remove it yourself when it is not needed", name)
	}
	return err
}

// noAttempt refuses while an attempt container is on the daemon. An attempt that awaits its
// judgement is item 3 of the drain check: no Go string of this command may name that relation.
func (u *upgradeRun) noAttempt() error {
	res, err := must(u.ctx, u.env.Runner, "list the attempt containers", attemptsCmd())
	if err != nil {
		return err
	}
	if names := strings.Fields(res.Stdout); len(names) > 0 {
		return fmt.Errorf("an attempt runs (%s): wait for it, then upgrade again", strings.Join(names, ", "))
	}
	return u.noJob()
}

// noJob refuses while a job of the open mode runs.
func (u *upgradeRun) noJob() error {
	jobs, err := jobsRunning(u.ctx, u.env)
	if err != nil {
		return err
	}
	if len(jobs) > 0 {
		return fmt.Errorf("a project of the open mode is being got running (%s): wait for it or stop it (underswell project stop NAME), then run this again", strings.Join(jobs, ", "))
	}
	return nil
}

// workflow is the workflow the drain check names: the one-step product's, which release.txt lists.
func (u *upgradeRun) workflow() string {
	p, _ := readPlaced(releaseDir(u.env, u.to.Version))
	return p.Text["WORKFLOW"]
}
