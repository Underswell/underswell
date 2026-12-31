package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// ServiceProcs is the runner service's cgroup.procs by absolute path (systemctl show -p
// ControlGroup uw-vessel): resolve runs in its own unit and reads it; absent or empty is confirmed.
const ServiceProcs = "/sys/fs/cgroup/system.slice/uw-vessel.service/cgroup.procs"

// windowsResolveProbe is the native Windows job census of resolve and quarantine, set only in
// Windows builds. It receives the runner Config; a nil probe or any error refuses.
var windowsResolveProbe func(Config) error

// errWindowsCensus marks a refusal of the fresh Windows census; it wraps the probe's error.
var errWindowsCensus = errors.New("runner: the windows job census refuses")

// Resolve moves a held slot forward with the service stopped (section 2.8). It checks
// for remaining processes, recovers a durable result or seals an interrupted step,
// and quarantines corrupt slots or, with acceptAbandoned, server-abandoned results.
// On Windows the evidence is the native census of the job SID, never a cgroup.
func (r *Runner) Resolve(ctx context.Context, acceptAbandoned bool) error {
	return r.resolveOn(ctx, acceptAbandoned, runtime.GOOS)
}

// resolveOn is Resolve on the platform goos: entryError first, then the platform's boundary.
func (r *Runner) resolveOn(ctx context.Context, acceptAbandoned bool, goos string) error {
	if err := r.entryError(goos); err != nil {
		return err
	}
	if goos == "windows" {
		return r.resolveWithWindowsBoundary(ctx, acceptAbandoned, windowsResolveProbe)
	}
	return r.resolveWithBoundary(ctx, acceptAbandoned, goos == "darwin")
}

func (r *Runner) resolveWithBoundary(ctx context.Context, acceptAbandoned, darwin bool) error {
	if darwin && !r.jobAccountEmpty() {
		return errors.New("runner: job account quiescence is unconfirmed; stop uw-vessel first")
	}
	st, ok, err := r.readSlot(ctx)
	if errors.Is(err, record.ErrCorrupt) {
		return r.quarantineCorruptSlot()
	}
	if err != nil || !ok {
		r.logf("nothing to resolve: %v", err)
		return err
	}
	if err := r.ownSlot(st); err != nil {
		return err
	}
	r.st = st
	if !darwin && !r.jobAccountEmpty() {
		return errors.New("runner: processes of uw-vessel.service remain; systemctl stop uw-vessel first")
	}
	x, err := r.loadExecution()
	if err != nil {
		return err
	}
	if st.StepRunning() {
		if recovered, err := r.recoverResult(x); err != nil || recovered {
			return err
		}
		return r.sealInterrupted(x)
	}
	if st.Phase != record.ResultSealed || !acceptAbandoned {
		return fmt.Errorf("runner: the slot is %s; nothing for resolve to do (blocked: %q)", st.Phase, st.Blocked)
	}
	p, err := r.readPin(ctx, st)
	if err != nil {
		return err
	}
	h, err := r.ask(ctx, p, r.helloMessage())
	if err != nil {
		return err
	}
	if h.Outstanding != nil {
		return fmt.Errorf("runner: execution %s is not settled on the server; not cleared", h.Outstanding.ExecutionID)
	}
	if err := r.unchanged(ctx, p); err != nil {
		return err
	}
	err = r.deliver(ctx, x)
	if err == nil {
		r.logf("the result was delivered; the slot is clear")
		return nil
	}
	if !errors.Is(err, errBlocked) || !abandonedBlock(r.st.Blocked) {
		return fmt.Errorf("runner: the server did not answer abandoned: %v", err)
	}
	return r.quarantineHeldSlot(r.st, darwin, r.Cfg.ExecDir(x.ExecutionID), func(dir string) {
		r.logf("abandoned result kept in %s; the slot is clear", dir)
	})
}

// windowsCensusGuard is the fresh guard of probe: each call passes the runner Config to probe
// again. A nil probe refuses; a probe error is wrapped in errWindowsCensus.
func (r *Runner) windowsCensusGuard(probe func(Config) error) func() error {
	return func() error {
		if probe == nil {
			return fmt.Errorf("%w: no native Windows census probe", errWindowsCensus)
		}
		if err := probe(r.Cfg); err != nil {
			return fmt.Errorf("%w: %w", errWindowsCensus, err)
		}
		return nil
	}
}

// resolveWithWindowsBoundary is Resolve on Windows with the census probe: probe must accept the
// Config before the slot is loaded, and again immediately before each recovery, seal,
// quarantine, delivered save and clear. A refusal keeps the durable bytes and the binding; an
// absent result is sealed interrupted and nothing is relaunched. It reads no cgroup.
func (r *Runner) resolveWithWindowsBoundary(ctx context.Context, acceptAbandoned bool, probe func(Config) error) error {
	guard := r.windowsCensusGuard(probe)
	if err := guard(); err != nil {
		return err
	}
	st, ok, err := r.readSlot(ctx)
	if errors.Is(err, record.ErrCorrupt) {
		return r.quarantineCorruptSlotGuarded(guard)
	}
	if err != nil || !ok {
		r.logf("nothing to resolve: %v", err)
		return err
	}
	if err := r.ownSlot(st); err != nil {
		return err
	}
	r.st = st
	x, err := r.loadExecution()
	if err != nil {
		return err
	}
	if st.StepRunning() {
		if err := guard(); err != nil {
			return err
		}
		if recovered, err := r.recoverResult(x); err != nil || recovered {
			return err
		}
		if err := guard(); err != nil {
			return err
		}
		return r.sealInterrupted(x)
	}
	if st.Phase != record.ResultSealed || !acceptAbandoned {
		return fmt.Errorf("runner: the slot is %s; nothing for resolve to do (blocked: %q)", st.Phase, st.Blocked)
	}
	p, err := r.readPin(ctx, st)
	if err != nil {
		return err
	}
	h, err := r.ask(ctx, p, r.helloMessage())
	if err != nil {
		return err
	}
	if h.Outstanding != nil {
		return fmt.Errorf("runner: execution %s is not settled on the server; not cleared", h.Outstanding.ExecutionID)
	}
	if err := r.unchanged(ctx, p); err != nil {
		return err
	}
	err = r.deliverGuarded(ctx, x, guard)
	if err == nil {
		r.logf("the result was delivered; the slot is clear")
		return nil
	}
	if errors.Is(err, errWindowsCensus) {
		return err
	}
	if !errors.Is(err, errBlocked) || !abandonedBlock(r.st.Blocked) {
		return fmt.Errorf("runner: the server did not answer abandoned: %v", err)
	}
	return r.quarantineHeldSlotGuarded(r.st, false, r.Cfg.ExecDir(x.ExecutionID), func(dir string) {
		r.logf("abandoned result kept in %s; the slot is clear", dir)
	}, guard)
}

// quarantineHeldSlot is the shared quarantine of resolve and ServerLost. On Windows it asks the
// native census immediately before the move; elsewhere it has no guard.
func (r *Runner) quarantineHeldSlot(st record.State, darwin bool, execDir string, logMove func(string)) error {
	var guard func() error
	if runtime.GOOS == "windows" {
		guard = r.windowsCensusGuard(windowsResolveProbe)
	}
	return r.quarantineHeldSlotGuarded(st, darwin, execDir, logMove, guard)
}

func (r *Runner) quarantineHeldSlotGuarded(st record.State, darwin bool, execDir string, logMove func(string), guard func() error) error {
	var extra []string
	if execDir != "" {
		extra = append(extra, execDir)
	}
	if darwin && !r.jobAccountEmpty() {
		r.st = st
		r.st.TerminationUnconfirmed = true
		return r.block("termination_unconfirmed during quarantine")
	}
	if err := checkFreshGuard(guard); err != nil {
		return err
	}
	q, err := r.Store.Quarantine(r.Now(), extra...)
	logMove(q)
	return err
}

func (r *Runner) quarantineCorruptSlot() error { return r.quarantineCorruptSlotGuarded(nil) }

// quarantineCorruptSlotGuarded moves a corrupt slot record with its exact bytes; an optional fresh
// guard is asked immediately before the move.
func (r *Runner) quarantineCorruptSlotGuarded(guard func() error) error {
	b, _ := os.ReadFile(filepath.Join(r.Cfg.StateDir(), "active.json"))
	r.logf("corrupt slot record: %q", b)
	if err := checkFreshGuard(guard); err != nil {
		return err
	}
	q, err := r.Store.Quarantine(r.Now())
	r.logf("moved to %s", q)
	return err
}

func abandonedBlock(reason string) bool { return strings.Contains(reason, wire.Abandoned) }
