package sandbox

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrSnapshotMissing is a verification whose snapshot volume does not exist (check 63a): the
// verifier container is not started, because docker would create an empty volume in its place.
var ErrSnapshotMissing = errors.New("the snapshot volume is missing")

// StartVerifierFor starts the verifier container of attemptID from the image digest the attempt recorded, once its
// snapshot volume is known to exist and the container's name to be free, and checks that the container runs exactly
// that image. A container that runs another image is removed through the one cleanup tool. Its /tmp is the one of
// toolTmp.
func (e *Engine) StartVerifierFor(ctx context.Context, attemptID, image, toolTmp string) (*Sandbox, error) {
	return e.StartVerifierDeps(ctx, attemptID, image, toolTmp, nil)
}

// StartVerifierDeps is StartVerifierFor with the attempt's dependency mounts, read-only at their fixed paths.
func (e *Engine) StartVerifierDeps(ctx context.Context, attemptID, image, toolTmp string, deps []DepMount) (*Sandbox, error) {
	args, err := VerifierArgsForDeps(attemptID, image, toolTmp, deps, e.Checker)
	if err != nil {
		return nil, err
	}
	return e.startVerifier(ctx, attemptID, image, args)
}

// startVerifier runs args as the attempt's verifier over its existing snapshot volume and checks the image it runs.
func (e *Engine) startVerifier(ctx context.Context, attemptID, image string, args []string) (*Sandbox, error) {
	volume, name := SnapshotVolume(attemptID), VerifierContainer(attemptID)
	found, err := e.existing(ctx, "volume", volume, "--filter=label="+LabelSnapshot+"="+attemptID)
	if err != nil {
		return nil, fmt.Errorf("looking for the snapshot volume %s: %w", volume, err)
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrSnapshotMissing, volume)
	}
	found, err = e.existing(ctx, "container", name)
	if err != nil {
		return nil, fmt.Errorf("looking for an existing container %s: %w", name, err)
	}
	if len(found) > 0 {
		return nil, fmt.Errorf("container %s already exists; it is not this verification's and is left alone", name)
	}
	started, err := e.docker(ctx, nil, args...)
	if err != nil {
		e.Remove(ctx, attemptID, "rm", "--force", "--volumes", name)
		return nil, stepErrorf("verifier", err)
	}
	sb := &Sandbox{AttemptID: attemptID, Container: name, ContainerID: strings.TrimSpace(started.Stdout)}
	runs, err := e.docker(ctx, nil, "inspect", "--format", "{{.Image}}", name)
	if err == nil && strings.TrimSpace(runs.Stdout) != image {
		err = fmt.Errorf("the verifier container runs image %s, not the attempt's %s", strings.TrimSpace(runs.Stdout), image)
	}
	if err != nil {
		e.Remove(ctx, attemptID, "rm", "--force", "--volumes", name)
		return nil, stepErrorf("verifier image", err)
	}
	sb.ImageID = image
	return sb, nil
}

// SnapshotDigest recomputes, in the verifier container, the content digest of the snapshot it
// mounts read-only at /work (check 63a): the volume's tar stream, read through VolumeDigest. A
// volume that holds an entry no snapshot can hold is ErrSnapshotRefused.
func (e *Engine) SnapshotDigest(ctx context.Context, sb *Sandbox) (string, error) {
	stream, err := e.execIn(ctx, sb, "tar", "-c", "-f", "-", "-C", WorkDir, ".")
	if err != nil {
		return "", stepErrorf("snapshot tar", err)
	}
	return VolumeDigest(strings.NewReader(stream.Stdout))
}

// Snapshots lists the attempt ids of every volume labelled uw.snapshot, sorted and without
// duplicates; a label value that is not a valid attempt id is not ours and is ignored. It says
// nothing about whose they are: the engine's recovery decides that from its own database.
func (e *Engine) Snapshots(ctx context.Context) ([]string, error) {
	values, err := e.listLabelled(ctx, []string{"volume", "ls"}, `{{.Label "`+LabelSnapshot+`"}}`, "label="+LabelSnapshot)
	if err != nil {
		return nil, fmt.Errorf("listing the snapshot volumes: %w", err)
	}
	seen := map[string]bool{}
	for _, v := range values {
		if ValidAttemptID(v) {
			seen[v] = true
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}
