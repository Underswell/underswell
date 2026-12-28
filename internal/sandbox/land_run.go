package sandbox

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"underswell/internal/sourcedriver"
)

// LandRequest is what the engine asks one landing for.
type LandRequest struct {
	Instance      string // the engine's --instance
	ProjectVolume string
	Attempt       string // the final attempt
	TargetRef     string
	Old, New      string
	DecisionID    string // the settled decision, named on each relayed removal line
}

// Landed is a landing's closed result: sourcedriver.LandUpdated, a known refusal or a retryable
// code, the observed target commit for target-moved and update-refused, and the measured time.
// Diagnostics holds the engine's own lines about the landing, never the writer's output (at most
// the one line about a left lock).
type Landed struct {
	Code, Observed string
	Elapsed        time.Duration
	Diagnostics    []string
}

// projectIDPattern takes the project id out of a project volume's name.
var projectIDPattern = regexp.MustCompile(`^uw-project-(.+)-repository$`)

// Land runs one project-writer container and removes it by its exact name through the cleanup tool,
// whatever the outcome. Both volumes must exist with their own labels first, so Docker never
// creates one. Only a closed result is accepted; anything else, a truncated stream or the limit is
// an error that never quotes the writer's output: the outcome is then not known. Neither volume is
// ever removed.
func (e *Engine) Land(ctx context.Context, req LandRequest) (Landed, error) {
	newID := e.newReadID
	if newID == nil {
		newID = randomUUID
	}
	id, err := newID()
	if err != nil {
		return Landed{}, fmt.Errorf("land: %w", err)
	}
	spec := LandSpec{LandID: id, Instance: req.Instance, Image: e.Image, ProjectVolume: req.ProjectVolume,
		Attempt: req.Attempt, TargetRef: req.TargetRef, Old: req.Old, New: req.New}
	args, err := LandArgs(spec, e.Checker)
	if err != nil {
		return Landed{}, fmt.Errorf("land: %w", err)
	}
	// LandTimeout bounds the whole landing (72a-2): the budget and the measured time start before the
	// first volume read, and a budget spent before the writer starts none.
	limit := e.landTimeout
	if limit == 0 {
		limit = LandTimeout
	}
	began := time.Now()
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := e.landPreflight(limited, spec); err != nil {
		if errors.Is(limited.Err(), context.DeadlineExceeded) {
			err = fmt.Errorf("%w of %ds before the writer started: %w", ErrLandTimeout, int(limit/time.Second), err)
		}
		return Landed{Elapsed: time.Since(began)}, err
	}
	out, runErr := e.Docker.RunCapped(limited, nil, sourcedriver.DiagnosticCap, args...)
	timedOut := errors.Is(limited.Err(), context.DeadlineExceeded)
	cancel()
	// Only a `docker run` that returned the writer's own exit code proves the writer exited; a failed
	// or signalled CLI (ExitCode -1) does not. The measured time includes that wait.
	if runErr != nil || timedOut || out.ExitCode < 0 {
		e.awaitLandExit(ctx, id, began)
	}
	elapsed := time.Since(began)
	rmErr := e.removeLand(ctx, id)
	res, err := landResult(out, runErr, timedOut, limit)
	if err != nil || rmErr != nil {
		return Landed{Elapsed: elapsed}, errors.Join(err, rmErr)
	}
	res.Elapsed = elapsed
	if res.Code == sourcedriver.LandCodeUpdateUncertain && leftLock(out, req.TargetRef) {
		line := fmt.Sprintf("land %s: a lock is left at %s; it is left for the owner", id, landLockPath(req.TargetRef))
		fmt.Fprintf(e.Log, "%s (actor: %s)\n", line, e.Actor)
		res.Diagnostics = []string{line}
	}
	if res.Code == sourcedriver.LandCodePackOverLimit {
		fmt.Fprintf(e.Log, "land %s: %s: the pack passed the limit of %d bytes (actor: %s)\n", id, res.Code, sourcedriver.LandPackLimit, e.Actor)
	}
	for _, removal := range removalLines(out) {
		line := fmt.Sprintf("land %s, decision %s: %s", id, req.DecisionID, removal)
		fmt.Fprintf(e.Log, "%s (actor: %s)\n", line, e.Actor)
		res.Diagnostics = append(res.Diagnostics, line)
	}
	return res, nil
}

// removalForms are the writer's two removal lines, with D2's name pattern: one tmp_pack_ file
// directly in objects/pack, removed with its size, or not removed.
var removalForms = []*regexp.Regexp{
	regexp.MustCompile(`^uw-land: (removed objects/pack/tmp_pack_[A-Za-z0-9]{6} [0-9]+ bytes)$`),
	regexp.MustCompile(`^uw-land: (could not remove objects/pack/tmp_pack_[A-Za-z0-9]{6})$`),
}

// removalLines are the writer's stderr lines, each whole and ended by LF, of exactly the two
// removal forms, without the prefix; any other text is neither recorded nor quoted.
func removalLines(out Capped) []string {
	if out.StderrTotal > sourcedriver.DiagnosticCap {
		return nil
	}
	lines := strings.Split(string(out.Stderr), "\n")
	var found []string
	for _, l := range lines[:len(lines)-1] { // the last element is not ended by LF
		for _, form := range removalForms {
			if m := form.FindStringSubmatch(l); m != nil {
				found = append(found, m[1])
			}
		}
	}
	return found
}

// landLockPath is the lock file of the request's own target ref in the project repository, as
// the writer sees it: the engine derives it itself and never takes a path from the writer.
func landLockPath(targetRef string) string {
	return sourcedriver.LandContainerPaths.Destination + "/" + targetRef + ".lock"
}

// leftLock reports whether the writer's last stderr line, whole and ended by LF, is exactly
// landLockPath. Any other text is neither recorded nor quoted.
func leftLock(out Capped, targetRef string) bool {
	if out.StderrTotal > sourcedriver.DiagnosticCap {
		return false
	}
	body, ended := strings.CutSuffix(string(out.Stderr), "\n")
	if !ended {
		return false
	}
	return body[strings.LastIndexByte(body, '\n')+1:] == landLockPath(targetRef)
}

// landPreflight reads both volumes' own labels, so Docker never creates one, and checks the
// writer's name is free; it fails once the budget is spent, so no writer starts after it.
func (e *Engine) landPreflight(ctx context.Context, spec LandSpec) error {
	project := projectIDPattern.FindStringSubmatch(spec.ProjectVolume)[1]
	if err := e.requireLabel(ctx, spec.ProjectVolume, "uw.project", project); err != nil {
		return err
	}
	if err := e.requireLabel(ctx, LandingVolume(spec.Attempt), LabelLanding, spec.Attempt); err != nil {
		return err
	}
	if err := e.requireFreeNames(ctx, []struct{ kind, name string }{{"container", spec.ContainerName()}}); err != nil {
		return fmt.Errorf("land: %w", err)
	}
	return ctx.Err()
}

// requireLabel refuses a volume that does not exist or whose label is not value.
func (e *Engine) requireLabel(ctx context.Context, volume, label, value string) error {
	res, err := e.docker(ctx, nil, "volume", "inspect", "--format", `{{index .Labels "`+label+`"}}`, volume)
	if err != nil {
		return fmt.Errorf("land: volume %s: %w", volume, err)
	}
	if got := strings.TrimSuffix(res.Stdout, "\n"); got != value {
		return fmt.Errorf("land: volume %s carries %s=%q, not %q", volume, label, got, value)
	}
	return nil
}

// withObserved are the codes that carry the observed target commit, and only they.
var withObserved = []string{sourcedriver.LandCodeTargetMoved, sourcedriver.LandCodeUpdateRefused}

// landResult accepts exactly one of the writer's closed results.
func landResult(out Capped, runErr error, timedOut bool, limit time.Duration) (Landed, error) {
	switch {
	case timedOut:
		return Landed{}, fmt.Errorf("%w of %ds", ErrLandTimeout, int(limit/time.Second))
	case runErr != nil:
		return Landed{}, fmt.Errorf("land: the container did not run: %w", runErr)
	case out.StdoutTotal > sourcedriver.DiagnosticCap || out.StderrTotal > sourcedriver.DiagnosticCap:
		return Landed{}, fmt.Errorf("land: output truncated past %d bytes", sourcedriver.DiagnosticCap)
	}
	line, ok := strings.CutSuffix(string(out.Stdout), "\n")
	if ok && !strings.Contains(line, "\n") {
		code, observed, has := strings.Cut(line, " ")
		known := slices.Contains(sourcedriver.LandRefusals, code) || slices.Contains(sourcedriver.LandRetryable, code)
		switch {
		case out.ExitCode == 0 && line == sourcedriver.LandUpdated:
			return Landed{Code: line}, nil
		case out.ExitCode == 1 && known && slices.Contains(withObserved, code) && has && commitPattern.MatchString(observed):
			return Landed{Code: code, Observed: observed}, nil
		case out.ExitCode == 1 && known && !slices.Contains(withObserved, code) && !has:
			return Landed{Code: code}, nil
		}
	}
	return Landed{}, fmt.Errorf("land: exit %d with a result that is not one of the closed results (%d bytes)", out.ExitCode, out.StdoutTotal)
}

// awaitLandExit waits, outside a context that may have ended, for the writer container to exit or
// for LandRemoveAfter since the landing began, whichever comes first: a writer whose `docker run`
// did not return its result may still be running. A wait that fails before that moment is not taken
// as an exit: the engine then waits for the moment.
func (e *Engine) awaitLandExit(ctx context.Context, id string, began time.Time) {
	after := e.landRemoveAfter
	if after == 0 {
		after = LandRemoveAfter
	}
	waitCtx, cancel := context.WithDeadline(context.WithoutCancel(ctx), began.Add(after))
	defer cancel()
	fmt.Fprintf(e.Log, "land %s: waiting for the writer's exit, at most until %ds after the landing began (actor: %s)\n", id, int(after/time.Second), e.Actor)
	if _, err := e.Docker.Run(waitCtx, nil, "wait", "uw-land-"+id); err != nil {
		<-waitCtx.Done()
	}
}

// removeLand removes one writer container by its exact name, actor-logged, outside a context that
// may have ended.
func (e *Engine) removeLand(ctx context.Context, id string) error {
	name := "uw-land-" + id
	if !IsLandContainer(name) {
		return fmt.Errorf("%q is not a project-writer container name", name)
	}
	stop, done := detached(ctx)
	defer done()
	args := []string{"rm", "--force", name}
	fmt.Fprintf(e.Log, "cleanup (actor: %s, land %s): docker %s\n", e.Actor, id, strings.Join(args, " "))
	_, err := e.Docker.Run(stop, nil, args...)
	return err
}
