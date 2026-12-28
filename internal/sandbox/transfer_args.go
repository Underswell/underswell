package sandbox

import (
	"errors"
	"fmt"

	"underswell/internal/sourcedriver"
)

// The transfer between workflow phases: the accepted commit's objects, copied with git's transport
// from the predecessor's worktree into an engine-owned volume before that worktree is destroyed,
// and cloned from it into the successor's fresh worktree. Only Docker named volumes hold candidate
// content; no host path does.

const (
	// LabelTransfer marks the transfer volume with its predecessor attempt. The volume carries no
	// attempt label, so the predecessor's teardown cannot remove it.
	LabelTransfer = "uw.transfer"

	// TransferDir is where the one-shot containers mount the transfer volume.
	TransferDir = "/transfer"

	// TransferRepo is the bare repository inside the transfer volume.
	TransferRepo = TransferDir + "/commit.git"

	// PinnedRef is the engine's pinned ref: after the copy it is the transfer repository's only
	// ref, at the accepted final commit (69, condition a). It is a branch so that the
	// successor's clone, with git's default refspec, fetches it and nothing else.
	PinnedRef = sourcedriver.CandidatePin

	// CanonicalConfig is the exact local config of every repository copyObjects preserves (the
	// transfer repository and the landing candidate), and the bytes the landing writer and the export
	// compare against: the three core keys of a bare repository and nothing else (the landing
	// addendum). It is the one constant the raw validation of package sourcedriver defines.
	CanonicalConfig = sourcedriver.CanonicalConfig
)

// TransferSpec names the objects of the transfer out of one predecessor attempt.
type TransferSpec struct {
	Predecessor string
	Image       string
	Volume      string // uw-<predecessor>-transfer, labelled uw.transfer=<predecessor>
	SourceWork  string // the predecessor's worktree, the copy's source
}

// NewTransferSpec derives the transfer's names from the predecessor attempt's id.
func NewTransferSpec(predecessor, image string) TransferSpec {
	return TransferSpec{
		Predecessor: predecessor,
		Image:       image,
		Volume:      TransferVolume(predecessor),
		SourceWork:  NewSpec(predecessor, image).WorkVolume,
	}
}

// TransferVolume is the name of the transfer volume out of the predecessor attempt.
func TransferVolume(predecessor string) string { return "uw-" + predecessor + "-transfer" }

// CopyContainer is the name of the one-shot object-copy container (the predecessor's).
func (s TransferSpec) CopyContainer() string { return "uw-" + s.Predecessor + "-transfer-copy" }

// PopulateContainer is the name of the one-shot population container (the successor's).
func (s TransferSpec) PopulateContainer(successor string) string {
	return "uw-" + successor + "-transfer-populate"
}

// VolumeCreateArgs create the transfer volume with its own label and no attempt label.
func (s TransferSpec) VolumeCreateArgs() []string {
	return []string{"volume", "create", "--label=" + LabelTransfer + "=" + s.Predecessor, s.Volume}
}

func (s TransferSpec) validate(check MountChecker, mounts ...Mount) error {
	if !attemptIDPattern.MatchString(s.Predecessor) {
		return fmt.Errorf("predecessor attempt id %q is not a plain lower-case name of 4 to 40 characters", s.Predecessor)
	}
	if s.Image == "" {
		return errors.New("sandbox image is empty")
	}
	for _, m := range append([]Mount{
		{Source: s.Volume, Target: TransferDir, Volume: true},
		{Source: s.SourceWork, Target: WorkDir, Volume: true, ReadOnly: true},
	}, mounts...) {
		if err := check.Check(m); err != nil {
			return err
		}
	}
	return nil
}

// objectPrepareArgs are the arguments of a one-shot container that prepares an engine-owned object
// volume mounted at dir (copied at each new target): CHOWN only, the volume as its one mount; the
// script refuses a volume that is not empty and gives the empty volume to the sandbox's user, with
// no chmod. kind names the volume in the refusal and the role label.
func objectPrepareArgs(attempt, image, volume, dir, kind string) []string {
	script := fmt.Sprintf(`if [ -n "$(ls -A %[1]s)" ]; then echo "the %[4]s volume is not empty" >&2; exit 1; fi; chown %[2]d:%[3]d %[1]s`,
		dir, SandboxUID, SharedGID, kind)
	return join(
		[]string{"run", "--rm"},
		hardening(attempt),
		[]string{"--label=uw.role=" + kind + "-prepare", "--user=0:0", "--cap-add=CHOWN", "--volume=" + volume + ":" + dir},
		[]string{"--entrypoint=sh", image, "-c", script},
	)
}

// objectCopyArgs are the arguments of a one-shot object-copy container: exactly the attempt's
// worktree read-only and the object volume at dir (nocopy, as the snapshot's clone container:
// Docker would otherwise copy the workdir's ownership onto the empty volume). It idles until the
// engine has run the copy through docker exec, and is then removed.
func objectCopyArgs(attempt, image, container, sourceWork, volume, dir, kind string) []string {
	return join(
		[]string{"run", "--detach", "--name=" + container},
		hardening(attempt),
		gitContainer(kind+"-copy", dir),
		[]string{
			"--volume=" + sourceWork + ":" + WorkDir + ":ro",
			"--volume=" + volume + ":" + dir + ":nocopy",
		},
		[]string{"--entrypoint=sleep", image, "infinity"},
	)
}

// TransferPrepareArgs are the arguments of the one-shot container that prepares the transfer
// volume: CHOWN only, the transfer volume as its one mount.
func TransferPrepareArgs(s TransferSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return objectPrepareArgs(s.Predecessor, s.Image, s.Volume, TransferDir, "transfer"), nil
}

// gitContainer are the flags of a one-shot git container: the sandbox's user, git with no
// system configuration, the given workdir.
func gitContainer(role, workdir string) []string {
	return []string{"--label=uw.role=" + role, "--user=" + SandboxUser, "--env=HOME=/tmp", "--env=GIT_CONFIG_NOSYSTEM=1", "--workdir=" + workdir}
}

// TransferCopyArgs are the arguments of the one-shot object-copy container out of the
// predecessor's worktree into the transfer volume (objectCopyArgs).
func TransferCopyArgs(s TransferSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return objectCopyArgs(s.Predecessor, s.Image, s.CopyContainer(), s.SourceWork, s.Volume, TransferDir, "transfer"), nil
}

// TransferPopulateArgs are the arguments of the successor's one-shot population container:
// exactly the transfer volume read-only and the successor's fresh worktree (nocopy). It carries
// the successor's attempt label, so the successor's teardown removes it.
func TransferPopulateArgs(s TransferSpec, successor string, check MountChecker) ([]string, error) {
	if !attemptIDPattern.MatchString(successor) {
		return nil, fmt.Errorf("successor attempt id %q is not a plain lower-case name of 4 to 40 characters", successor)
	}
	if successor == s.Predecessor {
		return nil, fmt.Errorf("attempt %s cannot be its own successor", successor)
	}
	work := NewSpec(successor, s.Image).WorkVolume
	if err := s.validate(check, Mount{Source: work, Target: WorkDir, Volume: true}); err != nil {
		return nil, err
	}
	return join(
		[]string{"run", "--detach", "--name=" + s.PopulateContainer(successor)},
		hardening(successor),
		gitContainer("transfer-populate", WorkDir),
		[]string{
			"--volume=" + s.Volume + ":" + TransferDir + ":ro",
			"--volume=" + work + ":" + WorkDir + ":nocopy",
		},
		[]string{"--entrypoint=sleep", s.Image, "infinity"},
	), nil
}
