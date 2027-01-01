package installcli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"strings"

	"underswell/internal/openimage"
)

// projectlessRefusal is what an installation with no registered project and no open one is told.
const projectlessRefusal = "this installation has no registered project: an upgrade or rollback of it is not supported: " +
	"nothing was changed; next: finish the setup wizard (underswell wizard) or underswell project add [NAME] FOLDER, or reinstall; " +
	"if a project was registered, run with the XDG_STATE_HOME that project add ran with"

// listedContainer is the whole answer of a listing that names one container or none, by its full ID.
var listedContainer = regexp.MustCompile("^(?:[0-9a-f]{64}\n?)?$")

// projectlessLate is projectlessRefusal at the look under the lock: by then the console may have been prepared.
func projectlessLate(v string) string {
	return strings.Replace(projectlessRefusal, "nothing was changed",
		"at most the console of "+v+" was prepared, not taken into use, and nothing else was changed", 1)
}

// hasOpenImages says whether the daemon shows an open project; a daemon that does not answer is an error, not none.
func hasOpenImages(ctx context.Context, env Env) (bool, error) {
	res, err := env.Runner.Run(ctx, docker(openimage.ListArgs("")...))
	if err == nil && res.Exit != 0 {
		err = fmt.Errorf("docker ended with status %d: %s", res.Exit, strings.TrimSpace(res.Stderr))
	}
	if err != nil {
		return false, fmt.Errorf("Docker did not list the open projects, so nothing was changed; next: see that Docker answers and run the command again: %w", err)
	}
	return strings.TrimSpace(res.Stdout) != "", nil
}

// refuseProjectless refuses a check or a rollback of an installation with no registered project (limit
// W-L1). A record that cannot be read refuses too.
func refuseProjectless(env Env) error {
	_, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return err
	}
	if !registered {
		if !hasEntry(openRecordDir(env)) {
			return errors.New(projectlessRefusal)
		}
		return errors.New("this installation has no registered project: a check of an upgrade and a rollback of it are not supported: " +
			"nothing was changed; next: finish the setup wizard (underswell wizard) or underswell project add [NAME] FOLDER, or reinstall; " +
			"if a project was registered, run with the XDG_STATE_HOME that project add ran with")
	}
	return nil
}

// upgradeProjectless takes an installation with no registered project to this release: only the open mode's
// projects and the sign-ins live on it. A database of an older form is backed up and migrated first; a newer
// one is refused.
func upgradeProjectless(ctx context.Context, std IO, env Env, target string) (err error) {
	if err := env.Images.Check(); err != nil {
		return err
	}
	unlock, err := holdWizardLock(env.StateDir, false)
	if err != nil {
		return err
	}
	defer unlock()
	env.unlockWizard = unlock
	env.locked = true // upgrade holds the lock
	// Everything that up will ask of the machine is asked before the page stops and the database is migrated.
	if err := reportPreflight(std.Stdout, Preflight(ctx, env)); err != nil {
		return fmt.Errorf("%w; the installation was not changed", err)
	}
	// No project is registered here, so an application that the daemon has is the console's page, or one this state
	// folder does not know.
	apps, err := must(ctx, env.Runner, "look for an application", docker("ps", "--all", "--no-trunc", "--quiet", "--filter=name=^/?"+appContainer+"$"))
	if err != nil {
		return err
	}
	// The role is asked of, and the stop is given to, this ID: the name may be another container by then.
	if !listedContainer.MatchString(apps.Stdout) {
		return errors.New("the daemon's answer about the application is not understood")
	}
	page := strings.TrimSpace(apps.Stdout)
	if page != "" && !roleIsWizard(ctx, env, page) {
		return errors.New("this daemon runs the application of a project that is not registered in this state folder: nothing was changed; " +
			"next: run with the XDG_STATE_HOME that project add ran with")
	}
	jobs, err := must(ctx, env.Runner, "list the running jobs", docker("ps", "--quiet", "--filter=label=uw.role=open-job"))
	if err != nil {
		return err
	}
	if strings.TrimSpace(jobs.Stdout) != "" {
		return errors.New("a project is being got running; wait for it or stop it, then upgrade: nothing was changed")
	}
	u := &upgradeRun{ctx: ctx, std: std, env: env, facts: map[string]string{}}
	if u.n, err = readDBVersion(ctx, env); err != nil {
		return err
	}
	if u.n > schema {
		return fmt.Errorf("the database is at %d, which is newer than the %d of this release: nothing was changed; "+
			"next: underswell upgrade to the release that migrated it, or to a newer one", u.n, schema)
	}
	// The sign-ins are read and the runtimes chosen before the page stops: one that does not read stops nothing.
	chosen, err := chooseRuntimes(ctx, std, env)
	if err != nil {
		return err
	}
	for _, image := range env.Images.table() {
		if err := ensureImage(ctx, env, image); err != nil {
			return err
		}
	}
	// The identities are checked whole, as in the normal upgrade, before the page stops and the database is migrated:
	// the identity images of this release, with its bridge, are built and each sign-in is checked in them.
	ids := &upgradeRun{ctx: ctx, std: std, env: env, facts: map[string]string{}}
	if err := ids.identities(); err != nil {
		return fmt.Errorf("%w; the installation was not changed; next: underswell upgrade %s again", err, target)
	}
	// The page must not hold the database while it is migrated; up starts it again, of this release.
	if page != "" {
		if _, err := must(ctx, env.Runner, "stop the console's page", docker("stop", "-t", stopGrace, page)); err != nil {
			return err
		}
	}
	linked := false
	defer func() { // every cut up to the switch of the command: the same command goes on
		if err != nil && !linked {
			err = fmt.Errorf("%w; the sign-ins and the open projects are as before; next: underswell upgrade %s again", err, target)
		}
	}()
	fmt.Fprintln(std.Stdout, "warning: there is no way back after this upgrade: this installation has no registered project, "+
		"and underswell rollback of it is not supported")
	if err := u.projectlessForm(target); err != nil {
		return err
	}
	maps.Copy(u.facts, ids.facts) // projectlessForm may have taken the facts of an earlier run
	if err := saveIdentities(ctx, env, u.facts); err != nil {
		return err
	}
	env.Images = u.built(chosen)
	if err := ensureImages(ctx, std, env); err != nil {
		return err
	}
	if err := switchLink(env.Link, filepath.Join(releaseDir(env, target), "underswell")); err != nil {
		return err
	}
	linked = true
	fmt.Fprintln(std.Stdout, "the command is now "+target)
	if err := switchConsole(std, &env, target); err != nil {
		return err
	}
	env.Terminal = nil // an upgrade never goes on into the setup wizard
	env.upgrading = true
	return up(ctx, std, env)
}
