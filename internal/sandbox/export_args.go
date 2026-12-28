package sandbox

import (
	"errors"
	"fmt"
	"regexp"

	"underswell/internal/sourcedriver"
)

// The engine-owned one-shot export container: after the authorized landing, uw-export checks that
// the target is at the landed commit and streams that ref's bundle on stdout, checking the bundle
// header against the binding before any byte leaves. It is the writer's argv with uw-land's
// hardening flag for flag, its own name, role and entrypoint, and only the project volume,
// read-only, at /destination. Like the writer it belongs to no attempt: it is scoped by
// uw.role=export and uw.instance. No lock and no export state are added.

const (
	// ExportDir is where the exporter mounts the project volume, read-only.
	ExportDir = "/destination"

	// RoleExport is the role label value of an export container.
	RoleExport = "export"
)

// exportNamePattern is the exact name of an export container.
var exportNamePattern = regexp.MustCompile(`^uw-export-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsExportContainer says whether name is exactly an export container's name.
func IsExportContainer(name string) bool { return exportNamePattern.MatchString(name) }

// ExportSpec is one export's immutable binding, all from the settled landing.
type ExportSpec struct {
	ExportID      string // a fresh lower-case UUID per export
	Instance      string // the engine's --instance
	Image         string
	ProjectVolume string // the configured project volume, uw-project-<project-id>-repository
	TargetRef     string // refs/heads/<branch>
	Commit        string // the settled landed commit
}

// ContainerName is the export container's name, uw-export-<uuid>.
func (s ExportSpec) ContainerName() string { return "uw-export-" + s.ExportID }

func (s ExportSpec) exporterArgs() []string {
	return []string{"--target-ref=" + s.TargetRef, "--commit=" + s.Commit}
}

func (s ExportSpec) validate(check MountChecker) error {
	switch {
	case !readIDPattern.MatchString(s.ExportID):
		return errors.New("the export id is not a lower-case UUID")
	case !ValidInstance(s.Instance):
		return fmt.Errorf("engine instance %q cannot be a label value", s.Instance)
	case s.Image == "":
		return errors.New("sandbox image is empty")
	case !IsProjectVolume(s.ProjectVolume):
		return fmt.Errorf("volume %q is not a project volume uw-project-<project-id>-repository", s.ProjectVolume)
	}
	// The exporter's own validation of its two flags: the engine never builds an argv it would refuse.
	if _, err := sourcedriver.ParseExportArgs(s.exporterArgs()); err != nil {
		return err
	}
	return check.Check(Mount{Source: s.ProjectVolume, Target: ExportDir, Volume: true, ReadOnly: true})
}

// ExportArgs are the export container's arguments.
func ExportArgs(s ExportSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return join(
		[]string{
			"run", "--name=" + s.ContainerName(), "--label=uw.role=" + RoleExport, "--label=" + LabelInstance + "=" + s.Instance,
			"--read-only", "--cap-drop=ALL",
			"--security-opt=no-new-privileges", "--network=none", "--init",
			"--cpus=" + cpus, "--memory=" + memory, "--memory-swap=" + memory, "--pids-limit=" + pidsLimit,
			"--user=" + SandboxUser,
			tmpfsFlag(HelperTmpfsBytes),
			"--volume=" + s.ProjectVolume + ":" + ExportDir + ":ro,nocopy",
			"--workdir=/tmp", "--entrypoint=" + Exporter,
			s.Image,
		},
		s.exporterArgs(),
	), nil
}
