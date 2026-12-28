package sandbox

// The open mode's containers (cut 2): a task's sandbox and its verifier run in the project's own image, with the
// flags the open image gives in place of the closed hardening, and with the present release's programs mounted
// read-only at OpenBinDir. Every other container of the attempt stays as in the closed mode.

import (
	"context"
	"fmt"
)

// OpenBinDir is where the present release's programs are mounted in an open container. It is Underswell's own path:
// not under /uw, the agent's folder, where a preparation may have put the project's tools, which a mount would hide.
const OpenBinDir = "/opt/underswell/bin"

// Open is how one open container runs, set by the engine or the verifier alone.
type Open struct {
	Args []string // in place of the closed hardening: limits and network
	Bin  string   // the volume with the release's programs
	// After runs once the container is up and before anything works in it: it cuts the outside servers off.
	After func(ctx context.Context, container string) error
}

func (o *Open) binVolume(check MountChecker) (string, error) {
	if o.Bin == "" {
		return "", fmt.Errorf("the open container has no volume of the release's programs")
	}
	return "--volume=" + o.Bin + ":" + OpenBinDir + ":ro", check.Check(Mount{Source: o.Bin, Target: OpenBinDir, Volume: true, ReadOnly: true})
}

// openRunArgs are the arguments of an open sandbox: root in the project's image, the tool server of the release with
// every tool (--open) on the worktree (--work). The group is the one the model's bridge has, so that it reaches the socket.
func openRunArgs(s Spec, o *Open, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	bin, err := o.binVolume(check)
	if err != nil {
		return nil, err
	}
	return join(
		[]string{"run", "--detach", "--name=" + s.ContainerName()},
		o.Args,
		[]string{
			"--label=" + labelAttempt + "=" + s.AttemptID,
			"--label=uw.role=sandbox",
			fmt.Sprintf("--user=0:%d", SharedGID),
			"--env=GIT_AUTHOR_NAME=Agent",
			"--env=GIT_AUTHOR_EMAIL=agent@project.invalid",
			"--env=GIT_COMMITTER_NAME=Agent",
			"--env=GIT_COMMITTER_EMAIL=agent@project.invalid",
		},
		s.volumes(),
		[]string{bin, "--entrypoint=" + OpenBinDir + "/uw-toolserver", s.Image, "serve", SockPath, "--open", "--work"},
	), nil
}

// openVerifierArgs are the arguments of an open verifier: the snapshot read-only at /work, for the judge to lay over
// the project of the image.
func openVerifierArgs(attemptID, image string, o *Open, check MountChecker) ([]string, error) {
	if !attemptIDPattern.MatchString(attemptID) || !imageDigestPattern.MatchString(image) {
		return nil, fmt.Errorf("open verifier: attempt %q and image %q are not an attempt id and an image digest", attemptID, image)
	}
	volume := SnapshotVolume(attemptID)
	if err := check.Check(Mount{Source: volume, Target: WorkDir, Volume: true, ReadOnly: true}); err != nil {
		return nil, err
	}
	bin, err := o.binVolume(check)
	if err != nil {
		return nil, err
	}
	return join(
		[]string{"run", "--detach", "--name=" + VerifierContainer(attemptID)},
		o.Args,
		[]string{
			"--label=" + LabelSnapshot + "=" + attemptID,
			"--label=" + LabelRole + "=verifier",
			"--user=0:0",
			"--volume=" + volume + ":" + WorkDir + ":ro",
			bin,
			"--entrypoint=sleep", image, "infinity",
		},
	), nil
}

// StartVerifierOpen is StartVerifierDeps for an open container.
func (e *Engine) StartVerifierOpen(ctx context.Context, attemptID, image string, o *Open) (*Sandbox, error) {
	args, err := openVerifierArgs(attemptID, image, o, e.Checker)
	if err != nil {
		return nil, err
	}
	sb, err := e.startVerifier(ctx, attemptID, image, args)
	if err != nil {
		return nil, err
	}
	if o.After != nil {
		if err := o.After(ctx, sb.Container); err != nil {
			e.Remove(ctx, attemptID, "rm", "--force", "--volumes", sb.Container)
			return nil, stepErrorf("verifier network", err)
		}
	}
	return sb, nil
}
