package sandbox

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"underswell/internal/sourcedriver"
)

// The single-use target-read container: at task creation, under the engine's exclusion and before
// any row exists, uw-target-read reads the configured target ref from the project volume. The
// container belongs to no attempt, so it carries no attempt label: it is scoped by
// uw.role=target-read and uw.instance=<the engine's --instance>.

const (
	// TargetReadDir is where the read container mounts the project volume, read-only.
	TargetReadDir = "/destination"

	// TargetReader is the trusted reader's path in the sandbox image.
	TargetReader = "/usr/local/bin/uw-target-read"

	// LandWriter is the project writer's path in the sandbox image.
	LandWriter = "/usr/local/bin/uw-land"
	// Exporter is the in-container exporter in the sandbox image.
	Exporter = "/usr/local/bin/uw-export"

	// TargetReadTimeout bounds the whole read.
	TargetReadTimeout = 20 * time.Second

	// TargetReadOwnerMark is half of the limit: a measured read past it goes back to the owner, also
	// because the exclusion is held during the read.
	TargetReadOwnerMark = TargetReadTimeout / 2

	// LabelInstance names the engine instance that owns a target-read container.
	LabelInstance = "uw.instance"

	// RoleTargetRead is the role label value of a target-read container.
	RoleTargetRead = "target-read"
)

// TargetReadNeedsOwner says whether a measured read time sends the limit back to the owner.
func TargetReadNeedsOwner(elapsed time.Duration) bool { return elapsed > TargetReadOwnerMark }

var (
	// readIDPattern is a lower-case canonical UUID.
	readIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// targetReadNamePattern is the exact name of a target-read container.
	targetReadNamePattern = regexp.MustCompile(`^uw-read-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// instancePattern is the engine instance names a label value may carry.
	instancePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,62}$`)
)

// IsTargetReadContainer says whether name is exactly a target-read container's name.
func IsTargetReadContainer(name string) bool { return targetReadNamePattern.MatchString(name) }

// ValidInstance says whether an engine instance name can scope a target-read container.
func ValidInstance(instance string) bool { return instancePattern.MatchString(instance) }

// TargetReadSpec is one read's immutable binding.
type TargetReadSpec struct {
	ReadID        string // a fresh lower-case UUID per read
	Instance      string // the engine's --instance
	Image         string
	ProjectVolume string
	TargetRef     string // refs/heads/<branch>
	Base          string // the submitted base
}

// ContainerName is the read container's name, uw-read-<uuid>.
func (s TargetReadSpec) ContainerName() string { return "uw-read-" + s.ReadID }

func (s TargetReadSpec) readerArgs() []string {
	return []string{"--base=" + s.Base, "--target-ref=" + s.TargetRef}
}

func (s TargetReadSpec) validate(check MountChecker) error {
	switch {
	case !readIDPattern.MatchString(s.ReadID):
		return errors.New("the read id is not a lower-case UUID")
	case !ValidInstance(s.Instance):
		return fmt.Errorf("engine instance %q cannot be a label value", s.Instance)
	case s.Image == "":
		return errors.New("sandbox image is empty")
	case !IsProjectVolume(s.ProjectVolume):
		return fmt.Errorf("volume %q is not a project volume uw-project-<project-id>-repository", s.ProjectVolume)
	}
	// The reader's own validation of its two flags: the engine never builds an argv it would refuse.
	if _, err := sourcedriver.ParseArgs(s.readerArgs()); err != nil {
		return err
	}
	return check.Check(Mount{Source: s.ProjectVolume, Target: TargetReadDir, Volume: true, ReadOnly: true})
}

// TargetReadArgs are the read container's arguments: the source container's approved argv with the
// changes only.
func TargetReadArgs(s TargetReadSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return join(
		[]string{
			"run", "--name=" + s.ContainerName(), "--label=uw.role=" + RoleTargetRead, "--label=" + LabelInstance + "=" + s.Instance,
			"--read-only", "--cap-drop=ALL",
			"--security-opt=no-new-privileges", "--network=none", "--init",
			"--cpus=" + cpus, "--memory=" + memory, "--memory-swap=" + memory, "--pids-limit=" + pidsLimit,
			"--user=" + SandboxUser,
			tmpfsFlag(HelperTmpfsBytes),
			"--volume=" + s.ProjectVolume + ":" + TargetReadDir + ":ro,nocopy",
			"--workdir=/tmp", "--entrypoint=" + TargetReader,
			s.Image,
		},
		s.readerArgs(),
	), nil
}
