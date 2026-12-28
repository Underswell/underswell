package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Snapshot is a checked candidate snapshot (data-flow contract row 31).
type Snapshot struct {
	AttemptID     string
	Volume        string     // uw-<attempt>-snapshot
	Commit        string     // the final commit it holds
	ContentDigest string     // contentDigest of the volume, revision 1
	Image         string     // the image digest the attempt's sandbox ran: the verifier runs the same (63g)
	Files         []TreeFile // the manifest of the same stream, sorted by path
}

// Snapshot takes the candidate snapshot of the attempt's final commit: it creates the snapshot
// volume, gives it to the sandbox's user through the prepare container, clones the worktree's
// repository into it in the clone container, checks the clone with the same checkWorktree as the
// sandbox, lists the commit's tree, removes .git, computes the content digest from the volume's tar
// stream and removes the clone container. A snapshot that is not exactly the commit's files is
// ErrSnapshotRefused. On any failure what was created is destroyed through the one cleanup tool; on
// success only the volume remains.
func (e *Engine) Snapshot(ctx context.Context, sb *Sandbox, commit string) (Snapshot, error) {
	if !commitPattern.MatchString(commit) {
		return Snapshot{}, fmt.Errorf("final commit %q is not a 40-character commit digest", commit)
	}
	if !imageDigestPattern.MatchString(sb.ImageID) {
		return Snapshot{}, fmt.Errorf("the sandbox's image %q is not an image digest, so the verifier could not run the same", sb.ImageID)
	}
	spec := NewSnapshotSpec(sb.AttemptID, e.Image)
	prepare, err := SnapshotPrepareArgs(spec, e.Checker)
	if err != nil {
		return Snapshot{}, err
	}
	run, err := SnapshotCloneArgs(spec, e.Checker)
	if err != nil {
		return Snapshot{}, err
	}
	for _, o := range []struct{ kind, name string }{{"volume", spec.Volume}, {"container", spec.CloneContainer()}} {
		found, err := e.existing(ctx, o.kind, o.name)
		if err != nil {
			return Snapshot{}, fmt.Errorf("looking for an existing %s %s: %w", o.kind, o.name, err)
		}
		if len(found) > 0 {
			return Snapshot{}, fmt.Errorf("%s %s already exists; it is not this snapshot's and is left alone", o.kind, o.name)
		}
	}
	snap, err := e.takeSnapshot(ctx, spec, prepare, run, commit)
	if err != nil {
		cleanup, cancel := detached(ctx)
		defer cancel()
		if derr := e.DestroySnapshot(cleanup, spec.AttemptID); derr != nil {
			return Snapshot{}, fmt.Errorf("%w (and the cleanup failed: %v)", err, derr)
		}
		return Snapshot{}, err
	}
	e.Remove(ctx, spec.AttemptID, "rm", "--force", spec.CloneContainer())
	snap.Image = sb.ImageID
	return snap, nil
}

// takeSnapshot runs the steps of Snapshot once the names are known to be free.
func (e *Engine) takeSnapshot(ctx context.Context, spec SnapshotSpec, prepare, run []string, commit string) (Snapshot, error) {
	if _, err := e.docker(ctx, nil, spec.VolumeCreateArgs()...); err != nil {
		return Snapshot{}, stepErrorf("snapshot volume", err)
	}
	if _, err := e.docker(ctx, nil, prepare...); err != nil {
		return Snapshot{}, stepErrorf("snapshot prepare", err)
	}
	if _, err := e.docker(ctx, nil, run...); err != nil {
		return Snapshot{}, stepErrorf("snapshot clone container", err)
	}
	clone := &Sandbox{AttemptID: spec.AttemptID, Container: spec.CloneContainer()}
	for _, argv := range [][]string{snapshotCloneArgv(), snapshotCheckoutArgv(commit)} {
		if _, err := e.execIn(ctx, clone, argv...); err != nil {
			return Snapshot{}, stepErrorf("snapshot clone", err)
		}
	}
	if err := e.checkWorktree(ctx, clone, commit, "final commit"); err != nil {
		if errors.Is(err, ErrWorktreeDiffers) {
			return Snapshot{}, fmt.Errorf("%w: %v", ErrSnapshotRefused, err)
		}
		return Snapshot{}, err
	}
	tree, err := e.execIn(ctx, clone, snapshotTreeArgv(commit)...)
	if err != nil {
		return Snapshot{}, stepErrorf("snapshot tree", err)
	}
	if _, err := e.execIn(ctx, clone, "rm", "-rf", SnapshotDir+"/.git"); err != nil {
		return Snapshot{}, stepErrorf("snapshot remove .git", err)
	}
	stream, err := e.execIn(ctx, clone, "tar", "-c", "-f", "-", "-C", SnapshotDir, ".")
	if err != nil {
		return Snapshot{}, stepErrorf("snapshot tar", err)
	}
	digest, files, err := contentManifest(strings.NewReader(stream.Stdout), tree.Stdout)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{AttemptID: spec.AttemptID, Volume: spec.Volume, Commit: commit, ContentDigest: digest, Files: files}, nil
}

// execIn is Exec with the command's stderr in the error.
func (e *Engine) execIn(ctx context.Context, sb *Sandbox, argv ...string) (Result, error) {
	res, err := e.Exec(ctx, sb, argv...)
	if err != nil {
		return res, fmt.Errorf("%s: %w: %s", argv[0], err, strings.TrimSpace(res.Stderr))
	}
	return res, nil
}

// DestroySnapshot removes the attempt's verifier and clone containers and every volume labelled
// uw.snapshot=<attempt>, through the one cleanup tool, and checks that no container and no volume
// with that label is left. The engine calls it after the verdict.
func (e *Engine) DestroySnapshot(ctx context.Context, attemptID string) error {
	if !ValidAttemptID(attemptID) {
		return fmt.Errorf("attempt id %q is not valid", attemptID)
	}
	spec := NewSnapshotSpec(attemptID, e.Image)
	filter := "label=" + LabelSnapshot + "=" + attemptID
	for _, rm := range [][]string{{"rm", "--force", "--volumes", VerifierContainer(attemptID)}, {"rm", "--force", spec.CloneContainer()}} {
		e.Remove(ctx, attemptID, rm...)
	}
	containers, err := e.listLabelled(ctx, []string{"ps", "--all"}, "{{.Names}}", filter)
	if err != nil {
		return fmt.Errorf("listing the snapshot containers of attempt %s: %w", attemptID, err)
	}
	if len(containers) > 0 {
		return fmt.Errorf("containers of the snapshot of attempt %s are left after the cleanup: %s", attemptID, strings.Join(containers, ", "))
	}
	volumes, err := e.listLabelled(ctx, []string{"volume", "ls"}, "{{.Name}}", filter)
	if err != nil {
		return fmt.Errorf("listing the snapshot volumes of attempt %s: %w", attemptID, err)
	}
	for _, v := range volumes {
		if IsSessionVolume(v) {
			continue
		}
		e.Remove(ctx, attemptID, "volume", "rm", v)
	}
	left, err := e.listLabelled(ctx, []string{"volume", "ls"}, "{{.Name}}", filter)
	if err != nil {
		return fmt.Errorf("listing the snapshot volumes of attempt %s: %w", attemptID, err)
	}
	if len(left) > 0 {
		return fmt.Errorf("the snapshot of attempt %s is left after the cleanup: %s", attemptID, strings.Join(left, ", "))
	}
	return nil
}
