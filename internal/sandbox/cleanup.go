package sandbox

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// The one cleanup tool (AGENTS.md, "Lessons from the previous build"): every removal of an
// attempt's objects, in the sandbox's own Destroy, in the engine's teardown and in the crash
// recovery below, goes through Remove, which logs who removed what.

// Remove runs one docker removal command for the attempt and logs it with the actor. An
// object that is already gone is fine: what counts is the check of Leftovers.
func (e *Engine) Remove(ctx context.Context, attemptID string, args ...string) {
	_ = e.RemoveChecked(ctx, attemptID, args...)
}

// RemoveChecked is Remove for a caller that must not go on when the daemon refuses the removal: it logs
// the same line and returns the daemon's error. A removal that names a project volume this Engine cannot
// prove it created (recorded, and its nonce read again) is refused whole, logged with the actor, and
// removes nothing.
func (e *Engine) RemoveChecked(ctx context.Context, attemptID string, args ...string) error {
	if refused := e.projectVolumeRemovals(ctx, args); len(refused) > 0 {
		fmt.Fprintf(e.Log, "cleanup refused (actor: %s, attempt %s): docker %s\n", e.Actor, attemptID, strings.Join(args, " "))
		return fmt.Errorf("%w: %s", ErrProjectVolumeRemoval, strings.Join(refused, ", "))
	}
	fmt.Fprintf(e.Log, "cleanup (actor: %s, attempt %s): docker %s\n", e.Actor, attemptID, strings.Join(args, " "))
	_, err := e.Docker.Run(ctx, nil, args...)
	if err == nil {
		e.forgetRemoved(args)
	}
	return err
}

// kinds are the three kinds of object an attempt owns, in the order they can be removed:
// containers, then the network they were on, then the volumes they mounted.
var kinds = []struct {
	name     string
	list     []string // docker arguments before the filter and the format
	nameFmt  string
	labelFmt string
	remove   func(name string) []string
}{
	{"container", []string{"ps", "--all"}, "{{.Names}}", `{{.Label "` + labelAttempt + `"}}`,
		func(n string) []string { return []string{"rm", "--force", n} }},
	{"network", []string{"network", "ls"}, "{{.Name}}", `{{.Label "` + labelAttempt + `"}}`,
		func(n string) []string { return []string{"network", "rm", n} }},
	{"volume", []string{"volume", "ls"}, "{{.Name}}", `{{.Label "` + labelAttempt + `"}}`,
		func(n string) []string { return []string{"volume", "rm", n} }},
}

func (e *Engine) listLabelled(ctx context.Context, list []string, format, filter string) ([]string, error) {
	res, err := e.docker(ctx, nil, append(slices.Clone(list), "--format", format, "--filter="+filter)...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(res.Stdout), nil
}

// Orphans returns the attempt IDs of every container, network or volume that carries an
// attempt label, sorted and without duplicates. A label whose value is not a valid attempt
// ID is not ours and is ignored.
func (e *Engine) Orphans(ctx context.Context) ([]string, error) {
	seen := map[string]bool{}
	for _, k := range kinds {
		values, err := e.listLabelled(ctx, k.list, k.labelFmt, "label="+labelAttempt)
		if err != nil {
			return nil, fmt.Errorf("listing %ss by label: %w", k.name, err)
		}
		for _, v := range values {
			if ValidAttemptID(v) {
				seen[v] = true
			}
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}

// CleanupAttempt removes every container, then every network, then every volume that carries the
// attempt's label, through Remove, and checks that nothing is left. The session volumes and the
// project volume do not carry an attempt label and are never removed, even if something lists one.
func (e *Engine) CleanupAttempt(ctx context.Context, attemptID string) error {
	if !ValidAttemptID(attemptID) {
		return fmt.Errorf("attempt id %q is not valid", attemptID)
	}
	for _, k := range kinds {
		names, err := e.listLabelled(ctx, k.list, k.nameFmt, "label="+labelAttempt+"="+attemptID)
		if err != nil {
			return fmt.Errorf("listing %ss of attempt %s: %w", k.name, attemptID, err)
		}
		for _, name := range names {
			if IsSessionVolume(name) || IsProjectVolume(name) {
				continue
			}
			e.Remove(ctx, attemptID, k.remove(name)...)
		}
	}
	left, err := e.Leftovers(ctx, attemptID)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return fmt.Errorf("objects of attempt %s are left after the cleanup: %s", attemptID, strings.Join(left, ", "))
	}
	return nil
}
