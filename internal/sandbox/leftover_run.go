package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// leftoverFormat lists a land or export container's name, instance label, state and Created time,
// tab-separated because the Created time holds spaces.
const leftoverFormat = "{{.Names}}\t{{.Label \"" + LabelInstance + "\"}}\t{{.State}}\t{{.CreatedAt}}"

// createdLayout is Docker's CreatedAt: whole seconds, in the daemon's zone. A container listed at
// second s was created before s plus one second, so its deadline is counted from there and is
// never earlier than its real Created time plus its limit.
const createdLayout = "2006-01-02 15:04:05 -0700 MST"

// leftoverKind is one role the start-up recovery looks at.
type leftoverKind struct {
	role   string
	prefix string
	exact  func(name string) bool
	limit  time.Duration // a running one is waited for until its Created time plus this
	remove func(ctx context.Context, id string) error
}

// RecoverLandsAndExports is the start-up recovery (scoped to uw.instance, with the owner's item 2).
// For each container labelled uw.role=land or uw.role=export whose uw.instance is this engine's and
// whose name is exactly a writer's or an exporter's: one that has exited is removed through the
// cleanup tool, actor logged; any other state may still run, so it is waited for until its Created
// time plus LandRemoveAfter (a writer) or ExportTimeout (an exporter), never earlier even when the
// wait fails at once, and then removed the same way. Every other container under those labels is
// reported, never removed. It never reads or removes a <ref>.lock and touches no volume. A failed
// listing, a removal that failed or a running container whose Created time cannot be read (it is
// not removed) is an error, so the start fails.
func (e *Engine) RecoverLandsAndExports(ctx context.Context, instance string) ([]string, error) {
	if !ValidInstance(instance) {
		return nil, fmt.Errorf("engine instance %q cannot scope a recovery", instance)
	}
	kinds := []leftoverKind{
		{role: RoleLand, prefix: "uw-land-", exact: IsLandContainer, limit: limitOr(e.landRemoveAfter, LandRemoveAfter), remove: e.removeLand},
		{role: RoleExport, prefix: "uw-export-", exact: IsExportContainer, limit: limitOr(e.exportTimeout, ExportTimeout), remove: e.removeExport},
	}
	// Both listings come first: a wait that runs to its deadline then leaves no listing on a start
	// context that may have run out; each wait and removal has its own context.
	listed := make([]string, len(kinds))
	var failed []error
	for i, k := range kinds {
		res, err := e.docker(ctx, nil, "ps", "--all", "--format", leftoverFormat, "--filter=label=uw.role="+k.role)
		if err != nil {
			failed = append(failed, fmt.Errorf("listing the %s containers: %w", k.role, err))
			continue
		}
		listed[i] = res.Stdout
	}
	var reported []string
	for i, k := range kinds {
		r, err := e.recoverLeftovers(ctx, instance, k, listed[i])
		reported = append(reported, r...)
		failed = append(failed, err)
	}
	return reported, errors.Join(failed...)
}

// recoverLeftovers is RecoverLandsAndExports for one role's listing.
func (e *Engine) recoverLeftovers(ctx context.Context, instance string, k leftoverKind, listing string) ([]string, error) {
	var reported []string
	var failed []error
	for _, line := range strings.Split(strings.TrimSpace(listing), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) != 4 || fields[1] != instance || !k.exact(fields[0]) {
			reported = append(reported, line)
			fmt.Fprintf(e.Log, "recover (actor: %s): %s container %q is not this engine's exact %s container; not removed\n", e.Actor, k.role, fields[0], k.role)
			continue
		}
		name, state, created := fields[0], fields[2], fields[3]
		if state != "exited" {
			at, err := time.Parse(createdLayout, created)
			if err != nil {
				failed = append(failed, fmt.Errorf("%s (%s): its Created time %q cannot be read; not removed", name, state, created))
				continue
			}
			e.awaitLeftover(ctx, name, at.Add(time.Second+k.limit), k.limit)
		}
		if err := k.remove(ctx, strings.TrimPrefix(name, k.prefix)); err != nil {
			failed = append(failed, fmt.Errorf("remove %s: %w", name, err))
		}
	}
	return reported, errors.Join(failed...)
}

// awaitLeftover waits, outside a context that may have ended, for a leftover container to exit or
// for its deadline, whichever comes first. A wait that fails before the deadline is not taken as
// an exit: the engine then waits for the deadline (the rule of awaitLandExit).
func (e *Engine) awaitLeftover(ctx context.Context, name string, deadline time.Time, limit time.Duration) {
	now := e.leftoverNow
	if now == nil {
		now = time.Now
	}
	until := deadline.Sub(now())
	if until <= 0 {
		return
	}
	waitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), until)
	defer cancel()
	fmt.Fprintf(e.Log, "recover (actor: %s): waiting for %s's exit, at most until %ds after its Created time\n", e.Actor, name, int(limit/time.Second))
	if _, err := e.Docker.Run(waitCtx, nil, "wait", name); err != nil {
		<-waitCtx.Done()
	}
}

// limitOr is d, or def when d is not set.
func limitOr(d, def time.Duration) time.Duration {
	if d == 0 {
		return def
	}
	return d
}
