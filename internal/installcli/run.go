package installcli

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// Run is the command: args are the arguments after the program name. It answers the exit code:
// ExitUsage for a command line it cannot read, ExitFailure for a command that stopped (the
// reason and the next action are on Stderr), ExitOK otherwise.
func Run(ctx context.Context, args []string, std IO, env Env) int {
	c, err := Parse(args)
	if err != nil {
		fmt.Fprintln(std.Stderr, "underswell:", err)
		printUsage(std.Stderr)
		return ExitUsage
	}
	// A record that does not read never keeps a repair, a stop or a look from working; up looks for itself,
	// under the lock.
	if env.Images, err = withSessions(env.Images, env.StateDir); err != nil && !slices.Contains([]string{"up", "login", "down", "status", "help", "version"}, c.Name) {
		fmt.Fprintln(std.Stderr, "underswell:", err)
		return ExitFailure
	}
	// The records of the installation's choices; a command that records one repairs a bad one. The profile record of an
	// older release is not read: no start uses it.
	port, qerr := LoadPort(env.StateDir)
	limits, lerr := LoadLimits(env.StateDir)
	// The console bundle's record: its build and its placed copy.
	console, place, cerr := LoadConsole(env.StateDir, env.DataDir)
	env.Images.Port, env.Images.Limits = port, limits
	env.Images.Quiet = quietRecorded(env.StateDir)
	env.Images.Console, env.Images.ConsoleDir = console, place
	pins, terr := LoadToolPins(env.StateDir, env.Policy)
	if pins != "" {
		env.Images.Pins = toolPinsPath(env.StateDir)
	}
	if err = errors.Join(qerr, lerr, cerr, terr); err != nil && c.Name != "port" && c.Name != "limits" && c.Name != "console" && !(c.Name == "images" && c.Value == "pinned") {
		fmt.Fprintln(std.Stderr, "underswell:", err)
		return ExitFailure
	}
	env.locked = upInRollback(env.StateDir, c)
	if changes(c) && !env.locked {
		if err := refuseOpen(env.StateDir); err != nil {
			fmt.Fprintln(std.Stderr, "underswell:", err)
			return ExitFailure
		}
	}
	// Design section 7: none of these changes the installation under a running setup wizard.
	switch c.Name {
	case "up", "down", "enroll", "project add", "wizard":
		unlock, err := holdWizardLock(env.StateDir, c.Name == "wizard")
		if err != nil {
			fmt.Fprintln(std.Stderr, "underswell:", err)
			return ExitFailure
		}
		defer unlock()
		env.unlockWizard = unlock
	}
	switch c.Name {
	case "help":
		printUsage(std.Stdout)
	case "version":
		printVersion(std.Stdout, env.Images)
	case "up":
		err = up(ctx, std, env)
	case "wizard":
		err = wizardCommand(ctx, std, env)
	case "down":
		err = down(ctx, std, env)
	case "status":
		err = status(ctx, std, env)
	case "enroll":
		err = enroll(ctx, std, env)
	case "password-link":
		err = passwordLink(ctx, std, env, c.Value)
	case "login":
		err = login(ctx, std, env, c.Provider, c.Slot)
	case "project add":
		if c.Flag == "--open" {
			err = projectAddOpen(ctx, std, env, c)
		} else {
			err = projectAdd(ctx, std, env, c)
		}
	case "project open":
		err = projectOpen(ctx, std, env, c)
	case "project run", "project stop", "project status", "project say":
		err = projectRun(ctx, std, env, c)
	case "project deliver":
		err = projectDeliver(ctx, std, env)
	case "project sync":
		err = projectSync(ctx, std, env)
	case "project exclude", "project exclusions":
		err = exclusionsCommand(ctx, std, env, c)
	case "profile":
		err = chooseProfile(std, env, c.Value)
	case "port":
		err = choosePort(std, env, c.Value)
	case "limits":
		err = chooseLimits(std, env, c.Value)
	case "console":
		err = chooseConsole(std, env, c)
	case "upgrade":
		err = upgradeCommand(ctx, std, env, c)
	case "rollback":
		err = rollback(ctx, std, env, c)
	case "sources":
		err = sources(ctx, env, args[1:])
	case "images":
		err = trust(ctx, std, env, args[1:])
	default:
		err = fmt.Errorf("%q is not in this build yet", c.Name)
	}
	if errors.Is(err, errReported) {
		return ExitFailure
	}
	if err != nil {
		fmt.Fprintln(std.Stderr, "underswell:", err)
		return ExitFailure
	}
	return ExitOK
}
