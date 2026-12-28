package sandbox

import (
	"errors"
	"fmt"
)

// The replay container (lanes delivery B; estimate lc27): a one-shot git container of a rebuild attempt. It carries
// the rebuild's attempt label, so the attempt's teardown and orphan recovery remove it (CleanupAttempt), and the
// hardening of every helper: no network, a read-only root, no capability. It mounts exactly the source attempt's
// landing volume, read-only, and the rebuild's worktree. It never mounts a session, a project volume or a host path.

// ReplayContainer is the name of the replay container of a rebuild attempt.
func ReplayContainer(rebuild string) string { return "uw-" + rebuild + "-replay" }

// ReplayArgs are the arguments of the replay container of rebuild, which replays source's landing candidate.
func ReplayArgs(rebuild, source, image string, check MountChecker) ([]string, error) {
	for _, id := range []string{rebuild, source} {
		if !attemptIDPattern.MatchString(id) {
			return nil, fmt.Errorf("attempt id %q is not a plain lower-case name of 4 to 40 characters", id)
		}
	}
	if rebuild == source {
		return nil, fmt.Errorf("attempt %s cannot replay its own candidate", rebuild)
	}
	if image == "" {
		return nil, errors.New("sandbox image is empty")
	}
	landing, work := LandingVolume(source), NewSpec(rebuild, image).WorkVolume
	for _, m := range []Mount{
		{Source: landing, Target: LandingDir, Volume: true, ReadOnly: true},
		{Source: work, Target: WorkDir, Volume: true},
	} {
		if err := check.Check(m); err != nil {
			return nil, err
		}
	}
	return join(
		[]string{"run", "--detach", "--name=" + ReplayContainer(rebuild)},
		hardening(rebuild),
		gitContainer("replay", WorkDir),
		[]string{
			"--volume=" + landing + ":" + LandingDir + ":ro",
			"--volume=" + work + ":" + WorkDir + ":nocopy",
		},
		[]string{"--entrypoint=sleep", image, "infinity"},
	), nil
}
