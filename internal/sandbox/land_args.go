package sandbox

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"underswell/internal/sourcedriver"
)

// The engine-owned one-shot project-writer container and the landing addendum, option B: after an
// explicit land request, under the engine's exclusion, uw-land imports the retained candidate's
// objects into the project volume and moves the target from OLD to NEW once. The target-read
// container's argv with the writer's name, role, entrypoint and flags, and the addendum's two
// mounts: the project volume writable at /destination and the retained candidate read-only at
// /candidate. Like a read container it belongs to no attempt: it is scoped by uw.role=land and
// uw.instance.

const (
	// LandDestinationDir is where the writer mounts the project volume, writable.
	LandDestinationDir = "/destination"
	// LandCandidateDir is where the writer mounts the retained candidate volume, read-only.
	LandCandidateDir = "/candidate"

	// LandTimeout bounds the whole landing.
	LandTimeout = 60 * time.Second

	// LandRemoveAfter is how long after a landing began a writer container that has not exited may be
	// removed.
	LandRemoveAfter = 60 * time.Second

	// RoleLand is the role label value of a project-writer container.
	RoleLand = "land"
)

// ErrLandTimeout is a landing that passed LandTimeout: its outcome is not known.
var ErrLandTimeout = errors.New("the landing passed its limit")

// landNamePattern is the exact name of a project-writer container.
var landNamePattern = regexp.MustCompile(`^uw-land-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsLandContainer says whether name is exactly a project-writer container's name.
func IsLandContainer(name string) bool { return landNamePattern.MatchString(name) }

// LandSpec is one landing's immutable binding, all from the settled decision.
type LandSpec struct {
	LandID        string // a fresh lower-case UUID per landing
	Instance      string // the engine's --instance
	Image         string
	ProjectVolume string // the configured project volume, uw-project-<project-id>-repository
	Attempt       string // the final attempt: its retained candidate is uw-<attempt>-landing
	TargetRef     string // refs/heads/<branch>
	Old, New      string // the expected old commit and the approved final commit
}

// ContainerName is the writer container's name, uw-land-<uuid>.
func (s LandSpec) ContainerName() string { return "uw-land-" + s.LandID }

func (s LandSpec) writerArgs() []string {
	return []string{"--target-ref=" + s.TargetRef, "--old=" + s.Old, "--new=" + s.New}
}

func (s LandSpec) validate(check MountChecker) error {
	switch {
	case !readIDPattern.MatchString(s.LandID):
		return errors.New("the land id is not a lower-case UUID")
	case !ValidInstance(s.Instance):
		return fmt.Errorf("engine instance %q cannot be a label value", s.Instance)
	case s.Image == "":
		return errors.New("sandbox image is empty")
	case !IsProjectVolume(s.ProjectVolume):
		return fmt.Errorf("volume %q is not a project volume uw-project-<project-id>-repository", s.ProjectVolume)
	case !attemptIDPattern.MatchString(s.Attempt):
		return fmt.Errorf("final attempt id %q is not a plain lower-case name of 4 to 40 characters", s.Attempt)
	}
	// The writer's own validation of its three flags: the engine never builds an argv it would refuse.
	if _, err := sourcedriver.ParseLandArgs(s.writerArgs()); err != nil {
		return err
	}
	return errors.Join(
		check.Check(Mount{Source: s.ProjectVolume, Target: LandDestinationDir, Volume: true}),
		check.Check(Mount{Source: LandingVolume(s.Attempt), Target: LandCandidateDir, Volume: true, ReadOnly: true}))
}

// LandArgs are the writer container's arguments.
func LandArgs(s LandSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return join(
		[]string{
			"run", "--name=" + s.ContainerName(), "--label=uw.role=" + RoleLand, "--label=" + LabelInstance + "=" + s.Instance,
			"--read-only", "--cap-drop=ALL",
			"--security-opt=no-new-privileges", "--network=none", "--init",
			"--cpus=" + cpus, "--memory=" + memory, "--memory-swap=" + memory, "--pids-limit=" + pidsLimit,
			"--user=" + SandboxUser,
			tmpfsFlag(HelperTmpfsBytes),
			"--volume=" + s.ProjectVolume + ":" + LandDestinationDir + ":rw,nocopy",
			"--volume=" + LandingVolume(s.Attempt) + ":" + LandCandidateDir + ":ro,nocopy",
			"--workdir=/tmp", "--entrypoint=" + LandWriter,
			s.Image,
		},
		s.writerArgs(),
	), nil
}
