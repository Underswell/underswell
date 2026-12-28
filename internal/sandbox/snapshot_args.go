package sandbox

import (
	"errors"
	"fmt"
)

// The candidate snapshot of an attempt: after the observer ran on the final commit and before the
// teardown, a fresh clone of that commit into its own volume, with no .git, identified by its
// content digest.

const (
	// LabelSnapshot marks the snapshot volume. It is not the attempt label, so the teardown's leftover
	// check still proves that the attempt itself left nothing.
	LabelSnapshot = "uw.snapshot"

	// SnapshotDir is where the clone and prepare containers mount the snapshot volume.
	SnapshotDir = "/snapshot"
)

// SnapshotSpec names the objects of one attempt's snapshot.
type SnapshotSpec struct {
	AttemptID  string
	Image      string
	Volume     string // uw-<attempt>-snapshot, labelled uw.snapshot=<attempt>
	WorkVolume string // the attempt's worktree, the clone's source
}

// NewSnapshotSpec derives the snapshot's names from the attempt id.
func NewSnapshotSpec(attemptID, image string) SnapshotSpec {
	return SnapshotSpec{
		AttemptID:  attemptID,
		Image:      image,
		Volume:     SnapshotVolume(attemptID),
		WorkVolume: NewSpec(attemptID, image).WorkVolume,
	}
}

// SnapshotVolume is the name of the attempt's snapshot volume.
func SnapshotVolume(attemptID string) string { return "uw-" + attemptID + "-snapshot" }

// CloneContainer is the name of the one-shot clone container.
func (s SnapshotSpec) CloneContainer() string { return "uw-" + s.AttemptID + "-snapshot-clone" }

// VolumeCreateArgs create the snapshot volume with its own label.
func (s SnapshotSpec) VolumeCreateArgs() []string {
	return []string{"volume", "create", "--label=" + LabelSnapshot + "=" + s.AttemptID, s.Volume}
}

func (s SnapshotSpec) validate(check MountChecker) error {
	if !attemptIDPattern.MatchString(s.AttemptID) {
		return fmt.Errorf("attempt id %q is not a plain lower-case name of 4 to 40 characters", s.AttemptID)
	}
	if s.Image == "" {
		return errors.New("sandbox image is empty")
	}
	for _, m := range []Mount{
		{Source: s.Volume, Target: SnapshotDir, Volume: true},
		{Source: s.WorkVolume, Target: WorkDir, Volume: true, ReadOnly: true},
	} {
		if err := check.Check(m); err != nil {
			return err
		}
	}
	return nil
}

// snapshotPrepareScript refuses a volume that is not empty and gives the empty volume to the
// sandbox's user, with no chmod.
var snapshotPrepareScript = fmt.Sprintf(`if [ -n "$(ls -A %[1]s)" ]; then echo "the snapshot volume is not empty" >&2; exit 1; fi; chown %[2]d:%[3]d %[1]s`,
	SnapshotDir, SandboxUID, SharedGID)

// SnapshotPrepareArgs are the arguments of the one-shot container: a copy of PrepareArgs with less
// (CHOWN only, the snapshot volume as its one mount, chown with no chmod).
func SnapshotPrepareArgs(s SnapshotSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return join(
		[]string{"run", "--rm"},
		hardening(s.AttemptID),
		[]string{"--label=uw.role=snapshot-prepare", "--user=0:0", "--cap-add=CHOWN", "--volume=" + s.Volume + ":" + SnapshotDir},
		[]string{"--entrypoint=sh", s.Image, "-c", snapshotPrepareScript},
	), nil
}

// SnapshotCloneArgs are the arguments of the one-shot clone container: the agent container flags,
// the sandbox's user, exactly two volume mounts (the worktree read-only and the snapshot volume),
// no tool server. It idles until the engine has run the clone, the check and the removal of .git
// through docker exec, and is then removed.
func SnapshotCloneArgs(s SnapshotSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return join(
		[]string{"run", "--detach", "--name=" + s.CloneContainer()},
		hardening(s.AttemptID),
		[]string{
			"--label=uw.role=snapshot-clone",
			"--user=" + SandboxUser,
			"--env=HOME=/tmp",
			"--env=GIT_CONFIG_NOSYSTEM=1",
			"--workdir=" + SnapshotDir,
			"--volume=" + s.WorkVolume + ":" + WorkDir + ":ro",
			// nocopy: with --workdir=/snapshot, Docker creates /snapshot in the container (0:0
			// 755) and copies that ownership onto the empty volume, undoing the prepare container's chown;
			// nocopy turns the copy off (measured).
			"--volume=" + s.Volume + ":" + SnapshotDir + ":nocopy",
		},
		[]string{"--entrypoint=sleep", s.Image, "infinity"},
	), nil
}

// noHooks turns git's hooks off for one command (63b).
var noHooks = []string{"git", "-c", "core.hooksPath=/dev/null"}

// snapshotCloneArgv clones the worktree's repository with git's transport (--no-local: only the
// commits' objects cross, not the agent's config, hooks or index), without a checkout and
// without submodules.
func snapshotCloneArgv() []string {
	return join(noHooks, []string{"clone", "--no-local", "--no-checkout", "--no-recurse-submodules", WorkDir, SnapshotDir})
}

// snapshotCheckoutArgv puts the clone at the commit, detached.
func snapshotCheckoutArgv(commit string) []string {
	return join(noHooks, []string{"checkout", "--detach", "--no-recurse-submodules", commit})
}

// snapshotTreeArgv lists the commit's tree, every file with its mode, NUL-terminated.
func snapshotTreeArgv(commit string) []string {
	return []string{"git", "ls-tree", "-r", "-z", "--full-tree", commit}
}
