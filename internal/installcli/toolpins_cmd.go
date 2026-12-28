package installcli

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// pinsCommand is underswell images pin ECOSYSTEM VERSION | pinned on|off | deny DIGEST: it edits the installation's
// overlay of the toolchain policy and records it whole, after the release policy has accepted it. Like limits, it only
// records: the next underswell down and underswell up mount the overlay and pass the server its flag.
func pinsCommand(ctx context.Context, std IO, env Env, a trustAsk) error {
	if len(env.Policy) == 0 && (a.sub != "pinned" || a.on) {
		return errors.New("this build carries no toolchain policy to pin against")
	}
	text, err := LoadToolPins(env.StateDir, env.Policy)
	if err != nil && a.sub == "pinned" && !a.on {
		// The one way out of a record that breaks a rule: pinned off drops the whole overlay.
		fmt.Fprintln(std.Stdout, "the overlay broke a rule and was removed:", err)
		return SaveToolPins(env.StateDir, env.Policy, "")
	}
	if err != nil {
		return err
	}
	o := readToolPins(text)
	switch a.sub {
	case "pinned":
		o.Pinned = a.on
	case "deny":
		if !slices.Contains(o.Denies, a.digest) {
			o.Denies = append(o.Denies, a.digest)
		}
	case "pin":
		key := [2]string{a.eco, a.version}
		delete(o.Pins, key)
		merged, err := checkToolPins(env.Policy, o.text())
		if err != nil {
			return err
		}
		if err := requireDaemon(ctx, env); err != nil {
			return err
		}
		if o.Pins[key], err = resolveToolPin(ctx, env, merged, a.eco, a.version); err != nil {
			return err
		}
	default:
		return errors.New("images pin: unknown subcommand " + a.sub)
	}
	if _, err := checkToolPins(env.Policy, o.text()); err != nil && o.text() != "" {
		if a.sub == "pinned" && a.on {
			err = fmt.Errorf("%w; underswell images pin ECOSYSTEM VERSION pins one allowed version", err)
		}
		return err
	}
	if err := SaveToolPins(env.StateDir, env.Policy, o.text()); err != nil {
		return err
	}
	if a.sub == "pin" {
		fmt.Fprintf(std.Stdout, "pinned %s %s to %s%s", a.eco, a.version, o.Pins[[2]string{a.eco, a.version}], newline)
	}
	fmt.Fprintln(std.Stdout, "toolchain pins recorded; next: underswell down, underswell up")
	return nil
}
