package sandbox

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Landing is the retained landing candidate out of one final attempt: the bare repository
// LandingRepo in the volume uw-<attempt>-landing, whose only ref is PinnedRef at Commit.
type Landing struct {
	Attempt string
	Volume  string // uw-<attempt>-landing
	Commit  string // the final commit the pinned ref names
}

// objects is the landing candidate as an engine-owned object volume.
func (s LandingSpec) objects() objectVolume {
	return objectVolume{kind: "landing", label: LabelLanding, attempt: s.Attempt, volume: s.Volume,
		container: s.CopyContainer(), repo: LandingRepo}
}

// Landing copies the final commit's objects out of the final attempt's worktree, before its
// teardown, into the landing volume, through retain: the transfer's mechanism, with its refusals,
// its checked removal of the copy container and its destruction of what it created on any failure.
// On success only the volume remains, holding only the engine's pinned ref.
func (e *Engine) Landing(ctx context.Context, sb *Sandbox, commit string) (Landing, error) {
	if !commitPattern.MatchString(commit) {
		return Landing{}, fmt.Errorf("final commit %q is not a 40-character commit digest", commit)
	}
	spec := NewLandingSpec(sb.AttemptID, e.Image)
	prepare, err := LandingPrepareArgs(spec, e.Checker)
	if err != nil {
		return Landing{}, err
	}
	run, err := LandingCopyArgs(spec, e.Checker)
	if err != nil {
		return Landing{}, err
	}
	if err := e.retain(ctx, spec.objects(), prepare, run, commit); err != nil {
		return Landing{}, err
	}
	return Landing{Attempt: spec.Attempt, Volume: spec.Volume, Commit: commit}, nil
}

// DestroyLanding removes the attempt's landing volume through the one cleanup tool (destruction
// only through sandbox.Engine.Remove), and checks that it is left nowhere. Beside any other volume
// carrying the attempt's landing label it removes nothing and names those volumes. In the same act
// it removes one container, the engine's own copy container of the attempt, by its exact name, only
// when it carries the engine's labels and is not running (removeStoppedCopy).
func (e *Engine) DestroyLanding(ctx context.Context, attempt string) error {
	if !ValidAttemptID(attempt) {
		return fmt.Errorf("attempt id %q is not valid", attempt)
	}
	o := NewLandingSpec(attempt, e.Image).objects()
	o.stoppedCopyOnly = true
	return e.destroyObjects(ctx, o)
}

// stoppedCopyStates are the container states in which the copy container is not running, so
// DestroyLanding remove it.
var stoppedCopyStates = []string{"created", "exited", "dead"}

// removeStoppedCopy applies the stopped-copy rule to the copy container of a landing volume being
// destroyed: (a) only the container of that exact name, (c) only when it carries the engine's
// labels of the attempt (uw.attempt=<attempt>, uw.role=landing-copy), (b) only when it is not
// running, removed with a plain rm, which the daemon refuses for a running container, and
// (d) no other. A container that fails (b) or (c) keeps the volume: both are named, and the next
// start looks again.
func (e *Engine) removeStoppedCopy(ctx context.Context, o objectVolume) error {
	format := "{{.Names}}\t{{.State}}\t{{.Label \"" + labelAttempt + "\"}}\t{{.Label \"" + LabelRole + "\"}}"
	res, err := e.docker(ctx, nil, "ps", "--all", "--format", format, "--filter=name="+o.container)
	if err != nil {
		return fmt.Errorf("looking for the copy container %s: %w", o.container, err)
	}
	for _, line := range strings.Split(res.Stdout, "\n") {
		f := strings.Split(line, "\t")
		if f[0] != o.container {
			continue // the daemon's name filter also matches near names; they are never this one
		}
		if len(f) != 4 || f[2] != o.attempt || f[3] != o.kind+"-copy" {
			return fmt.Errorf("container %s does not carry the engine's labels of attempt %s; it and the volume %s are left alone", o.container, o.attempt, o.volume)
		}
		if !slices.Contains(stoppedCopyStates, f[1]) {
			return fmt.Errorf("the copy container %s is %s, not stopped: it is never killed by this path; it and the volume %s are kept", o.container, f[1], o.volume)
		}
		if err := e.RemoveChecked(ctx, o.attempt, "rm", o.container); err != nil {
			return fmt.Errorf("removing the stopped copy container %s: %w; the volume %s is kept", o.container, err, o.volume)
		}
		return nil
	}
	return nil
}

// UnresolvedLandingsError names the volumes labelled uw.landing that resolve to no single attempt.
// They are unknown: reported, and never deleted.
type UnresolvedLandingsError struct{ Names []string }

func (u *UnresolvedLandingsError) Error() string {
	return "landing volumes that resolve to no single attempt are left alone: " + strings.Join(u.Names, ", ")
}

// LandingVolumes lists, by final attempt, the landing volume of each attempt that has exactly
// its derived volume under its label: the pending candidates listed at start. Everything else
// labelled uw.landing is named in an *UnresolvedLandingsError, returned with the map.
func (e *Engine) LandingVolumes(ctx context.Context) (map[string]string, error) {
	out, unresolved, err := e.objectVolumes(ctx, "landing", LabelLanding, LandingVolume)
	if err != nil {
		return nil, err
	}
	if len(unresolved) > 0 {
		return out, &UnresolvedLandingsError{Names: unresolved}
	}
	return out, nil
}
