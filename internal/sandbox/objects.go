package sandbox

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// objectVolume is an engine-owned bare object volume out of one attempt's worktree: the transfer
// between workflow phases or the landing candidate. Both are the same mechanism at their own name,
// label, mount point and container.
type objectVolume struct {
	kind      string // "transfer" or "landing": names the volume in messages
	label     string // LabelTransfer or LabelLanding; its value is the attempt id
	attempt   string
	volume    string
	container string // the one-shot copy container
	repo      string // the bare repository inside the volume
	// stoppedCopyOnly is set by DestroyLanding (1B): the copy container is removed only by
	// removeStoppedCopy, never forced.
	stoppedCopyOnly bool
}

// retain copies commit's objects out of the attempt's worktree into the object volume: it
// refuses a destination that already exists, or any volume that already carries the attempt's
// label (not this volume's, left alone and named), creates the volume, gives it to the
// sandbox's user through the prepare container, runs copyObjects in the copy container and
// removes that container, checked. A removal that is refused or leaves the container, and a
// cancellation that lands after the last Git operation, are failures: on any failure what it
// created is destroyed through the one cleanup tool, outside the caller's context, and the
// first failure is kept. On success only the volume remains.
func (e *Engine) retain(ctx context.Context, o objectVolume, prepare, run []string, commit string) error {
	if err := e.requireFree(ctx, o); err != nil {
		return err
	}
	err := e.copyInto(ctx, o, prepare, run, commit)
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = e.removeCopyContainer(ctx, o)
	}
	if err != nil {
		cleanup, cancel := detached(ctx)
		defer cancel()
		if derr := e.destroyObjects(cleanup, o); derr != nil {
			return fmt.Errorf("%w (and the cleanup failed: %v)", err, derr)
		}
		return err
	}
	return nil
}

// requireFree refuses a volume or copy container name that is taken, or an attempt whose label
// is already on any volume: a label alone does not make a volume this one, so it is neither
// used nor removed.
func (e *Engine) requireFree(ctx context.Context, o objectVolume) error {
	for _, obj := range []struct{ kind, name string }{{"volume", o.volume}, {"container", o.container}} {
		found, err := e.existing(ctx, obj.kind, obj.name)
		if err != nil {
			return fmt.Errorf("looking for an existing %s %s: %w", obj.kind, obj.name, err)
		}
		if len(found) > 0 {
			return fmt.Errorf("%s %s already exists; it is not this %s's and is left alone", obj.kind, obj.name, o.kind)
		}
	}
	labelled, err := e.labelledObjects(ctx, o)
	if err != nil {
		return err
	}
	if len(labelled) > 0 {
		return fmt.Errorf("volumes %s already carry the %s label of attempt %s; they are not this %s's and are left alone",
			strings.Join(labelled, ", "), o.kind, o.attempt, o.kind)
	}
	return nil
}

// copyInto runs the steps of retain once the names are known to be free.
func (e *Engine) copyInto(ctx context.Context, o objectVolume, prepare, run []string, commit string) error {
	create := []string{"volume", "create", "--label=" + o.label + "=" + o.attempt, o.volume}
	if _, err := e.docker(ctx, nil, create...); err != nil {
		return stepErrorf(o.kind+" volume", err)
	}
	if _, err := e.docker(ctx, nil, prepare...); err != nil {
		return stepErrorf(o.kind+" prepare", err)
	}
	if _, err := e.docker(ctx, nil, run...); err != nil {
		return stepErrorf(o.kind+" copy container", err)
	}
	copier := &Sandbox{AttemptID: o.attempt, Container: o.container}
	return copyObjects(e.runnerIn(ctx, copier), WorkDir, o.repo, commit)
}

// removeCopyContainer removes the copy container through the one cleanup tool and checks that
// it is gone.
func (e *Engine) removeCopyContainer(ctx context.Context, o objectVolume) error {
	if err := e.RemoveChecked(ctx, o.attempt, "rm", "--force", o.container); err != nil {
		return fmt.Errorf("removing the copy container %s: %w", o.container, err)
	}
	left, err := e.existing(ctx, "container", o.container)
	if err != nil {
		return fmt.Errorf("looking for the copy container %s after its removal: %w", o.container, err)
	}
	if len(left) > 0 {
		return fmt.Errorf("the copy container %s is left after its removal", o.container)
	}
	return nil
}

// runnerIn runs the copy's commands in a one-shot container through docker exec.
func (e *Engine) runnerIn(ctx context.Context, sb *Sandbox) gitRunner {
	return func(argv ...string) (string, error) {
		res, err := e.execIn(ctx, sb, argv...)
		return res.Stdout, err
	}
}

// labelledObjects lists the volumes labelled <label>=<attempt>.
func (e *Engine) labelledObjects(ctx context.Context, o objectVolume) ([]string, error) {
	volumes, err := e.listLabelled(ctx, []string{"volume", "ls"}, "{{.Name}}", "label="+o.label+"="+o.attempt)
	if err != nil {
		return nil, fmt.Errorf("listing the %s volumes of attempt %s: %w", o.kind, o.attempt, err)
	}
	return volumes, nil
}

// destroyObjects removes the attempt's copy container and its object volume through the one cleanup tool, and checks
// that neither is left. The copy container is force-removed, except for DestroyLanding (stoppedCopyOnly), where
// removeStoppedCopy applies. When any volume other than the derived one carries the attempt's label (a session volume
// included), the ownership is ambiguous: it removes nothing and names those volumes.
func (e *Engine) destroyObjects(ctx context.Context, o objectVolume) error {
	volumes, err := e.labelledObjects(ctx, o)
	if err != nil {
		return err
	}
	var unexpected []string
	for _, v := range volumes {
		if v != o.volume {
			unexpected = append(unexpected, v)
		}
	}
	if len(unexpected) > 0 {
		return fmt.Errorf("volumes %s carry the %s label of attempt %s but are not its %s; nothing is removed and they are left alone",
			strings.Join(unexpected, ", "), o.kind, o.attempt, o.kind)
	}
	if o.stoppedCopyOnly {
		if err := e.removeStoppedCopy(ctx, o); err != nil {
			return err
		}
	} else {
		e.Remove(ctx, o.attempt, "rm", "--force", o.container)
	}
	if len(volumes) > 0 {
		e.Remove(ctx, o.attempt, "volume", "rm", o.volume)
	}
	left, err := e.existing(ctx, "container", o.container)
	if err != nil {
		return fmt.Errorf("looking for the copy container of attempt %s: %w", o.attempt, err)
	}
	more, err := e.labelledObjects(ctx, o)
	if err != nil {
		return err
	}
	if left = append(left, more...); len(left) > 0 {
		return fmt.Errorf("the %s of attempt %s is left after the cleanup: %s", o.kind, o.attempt, strings.Join(left, ", "))
	}
	return nil
}

// objectVolumes lists, by attempt, the volume of each attempt that has exactly its derived
// volume under label. Everything else carrying label (a value that is no attempt id, a name
// that is not the attempt's derived name, or an attempt whose label is on more than its
// derived volume: every volume of that attempt) is returned, sorted, as unresolved.
func (e *Engine) objectVolumes(ctx context.Context, kind, label string, derived func(string) string) (map[string]string, []string, error) {
	res, err := e.docker(ctx, nil, "volume", "ls", "--format", `{{.Name}} {{.Label "`+label+`"}}`, "--filter=label="+label)
	if err != nil {
		return nil, nil, fmt.Errorf("listing the %s volumes: %w", kind, err)
	}
	byAttempt := map[string][]string{}
	var unresolved []string
	for _, line := range strings.Split(strings.TrimSpace(res.Stdout), "\n") {
		if line == "" {
			continue
		}
		name, attempt, _ := strings.Cut(line, " ")
		if !ValidAttemptID(attempt) {
			unresolved = append(unresolved, name)
			continue
		}
		byAttempt[attempt] = append(byAttempt[attempt], name)
	}
	out := map[string]string{}
	for attempt, names := range byAttempt {
		if len(names) == 1 && names[0] == derived(attempt) {
			out[attempt] = names[0]
			continue
		}
		unresolved = append(unresolved, names...)
	}
	sort.Strings(unresolved)
	return out, unresolved, nil
}
