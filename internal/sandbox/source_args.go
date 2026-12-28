package sandbox

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"underswell/internal/sourcedriver"
)

// The source-preparation container of S2a: one trusted, engine-created container per attempt, with
// the project volume read-only and the attempt's fresh work volume writable, that runs uw-source
// and exits before any agent, identity or verifier container starts.

const (
	// SourceDir is where the source container mounts the project volume, read-only.
	SourceDir = "/source"

	// SourceDriver is the trusted driver's path in the sandbox image.
	SourceDriver = "/usr/local/bin/uw-source"

	// SourcePreparationTimeout bounds the whole preparation (provisional).
	SourcePreparationTimeout = 60 * time.Second

	// SourcePreparationOwnerMark is half of the limit: a measured preparation past it sends the limit
	// back to the owner.
	SourcePreparationOwnerMark = SourcePreparationTimeout / 2

	// SourceDiagnosticOwnerMark is half of the per-stream diagnostic cap: a child's stream past it
	// sends that limit back to the owner.
	SourceDiagnosticOwnerMark = sourcedriver.DiagnosticCap / 2
)

// PreparationNeedsOwner says whether a measured preparation time sends the limit back to the owner.
func PreparationNeedsOwner(elapsed time.Duration) bool { return elapsed > SourcePreparationOwnerMark }

// PreparationOwnerLimits names each limit of a measured preparation that goes back to the owner:
// "time" past half of the whole-preparation limit, then "<step> stdout" or "<step> stderr" for each
// child stream past half of its diagnostic cap, in the report's order.
func PreparationOwnerLimits(elapsed time.Duration, r sourcedriver.Report) []string {
	var limits []string
	if PreparationNeedsOwner(elapsed) {
		limits = append(limits, "time")
	}
	for _, c := range r.Diagnostics {
		if c.Stdout > SourceDiagnosticOwnerMark {
			limits = append(limits, c.Step+" stdout")
		}
		if c.Stderr > SourceDiagnosticOwnerMark {
			limits = append(limits, c.Step+" stderr")
		}
	}
	return limits
}

// projectVolumePattern is the exact configured name uw-project-<project-id>-repository of the
// persistent project volume.
var projectVolumePattern = regexp.MustCompile(`^uw-project-[a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])?-repository$`)

// IsProjectVolume says whether name has the shape of a persistent project volume. Such a
// volume is mounted only by the source container, read-only, and never removed by cleanup.
func IsProjectVolume(name string) bool { return projectVolumePattern.MatchString(name) }

// SourceSpec is the engine's immutable binding for one attempt's source preparation.
type SourceSpec struct {
	AttemptID     string
	Image         string
	ProjectVolume string
	TargetRef     string // refs/heads/<branch>
	Base          string // the task's pinned base commit
}

// ContainerName is the name of the source container.
func (s SourceSpec) ContainerName() string { return "uw-" + s.AttemptID + "-source" }

func (s SourceSpec) driverArgs() []string {
	return []string{"--base=" + s.Base, "--target-ref=" + s.TargetRef}
}

func (s SourceSpec) validate(check MountChecker) error {
	if !attemptIDPattern.MatchString(s.AttemptID) {
		return fmt.Errorf("attempt id %q is not a plain lower-case name of 4 to 40 characters", s.AttemptID)
	}
	if s.Image == "" {
		return errors.New("sandbox image is empty")
	}
	if !IsProjectVolume(s.ProjectVolume) {
		return fmt.Errorf("volume %q is not a project volume uw-project-<project-id>-repository", s.ProjectVolume)
	}
	// The driver's own validation of its two flags: the engine never builds an argv the
	// driver would refuse.
	if _, err := sourcedriver.ParseArgs(s.driverArgs()); err != nil {
		return err
	}
	for _, m := range []Mount{
		{Source: s.ProjectVolume, Target: SourceDir, Volume: true, ReadOnly: true},
		{Source: NewSpec(s.AttemptID, s.Image).WorkVolume, Target: WorkDir, Volume: true},
	} {
		if err := check.Check(m); err != nil {
			return err
		}
	}
	return nil
}

// SourceArgs are the arguments of the source container, exactly the argv in its written order. It
// runs in the foreground; its stopped container stays with the attempt until the attempt's teardown
// removes it.
func SourceArgs(s SourceSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return join(
		[]string{
			"run", "--name=" + s.ContainerName(), "--label=" + labelAttempt + "=" + s.AttemptID,
			"--label=uw.role=source", "--read-only", "--cap-drop=ALL",
			"--security-opt=no-new-privileges", "--network=none", "--init",
			"--cpus=" + cpus, "--memory=" + memory, "--memory-swap=" + memory, "--pids-limit=" + pidsLimit,
			"--user=" + SandboxUser,
			tmpfsFlag(HelperTmpfsBytes),
			"--volume=" + s.ProjectVolume + ":" + SourceDir + ":ro,nocopy",
			"--volume=" + NewSpec(s.AttemptID, s.Image).WorkVolume + ":" + WorkDir + ":rw,nocopy",
			"--workdir=/tmp", "--entrypoint=" + SourceDriver,
			s.Image,
		},
		s.driverArgs(),
	), nil
}
