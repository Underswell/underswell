package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// A successor's start from its predecessor's transfer volume. The population container mounts
// exactly the transfer volume read-only and the fresh worktree; it clones the pinned ref, checks
// the worktree out at the accepted commit, and the engine measures the starting tree from its tar
// stream before removing it, checked. Only then does the sandbox start: until the measurement is
// done no agent and no tool server can reach the worktree.

// planTransfer checks a transfer request and puts the population container's arguments in p. It
// returns that container's name, which must be free.
func (e *Engine) planTransfer(p *startPlan) (string, error) {
	req := p.req
	if req.ProjectDir != "" || req.ProjectVolume != "" || req.TargetRef != "" {
		return "", errors.New("a request names a transfer and another source; the sources never mix")
	}
	if !ValidAttemptID(req.Transfer) {
		return "", fmt.Errorf("predecessor attempt id %q is not valid", req.Transfer)
	}
	spec := NewTransferSpec(req.Transfer, e.Image)
	args, err := TransferPopulateArgs(spec, req.AttemptID, e.Checker)
	if err != nil {
		return "", err
	}
	p.transfer = args
	return spec.PopulateContainer(req.AttemptID), nil
}

// populateFromTransfer runs the population container, clones the transfer into the worktree,
// measures the starting tree into sb.StartDigest and removes the container through the one cleanup
// tool, checked. The container is named on sb while this start owns it (its run succeeded, or
// failed or was cancelled and left it with the successor's label), so that on any failure, a
// cancellation included, the start's teardown removes it outside the start's context, before the
// volumes it mounts.
func (e *Engine) populateFromTransfer(ctx context.Context, p startPlan, sb *Sandbox) error {
	name := NewTransferSpec(p.req.Transfer, e.Image).PopulateContainer(p.spec.AttemptID)
	_, err := e.docker(ctx, nil, p.transfer...)
	found, unanswered := err == nil, error(nil)
	if err != nil {
		found, unanswered = e.createdByThisStart(ctx, "container", name, p.spec.AttemptID)
	}
	if found {
		sb.PopulationContainer = name
	}
	if err != nil {
		return stepErrorf("transfer population container", withUnanswered(err, unanswered))
	}
	digest, err := e.measureTransfer(ctx, p, name)
	if err != nil {
		return err
	}
	if err := e.RemoveChecked(ctx, p.spec.AttemptID, "rm", "--force", name); err != nil {
		return stepErrorf("transfer population container", fmt.Errorf("removing %s: %w", name, err))
	}
	sb.PopulationContainer = ""
	sb.StartDigest = digest
	return nil
}

// measureTransfer clones the transfer into the worktree in the population container and returns
// the starting tree's content digest.
func (e *Engine) measureTransfer(ctx context.Context, p startPlan, name string) (string, error) {
	pop := &Sandbox{AttemptID: p.spec.AttemptID, Container: name}
	if err := populateFrom(e.runnerIn(ctx, pop), TransferRepo, WorkDir, p.req.BaseCommit); err != nil {
		return "", stepErrorf("transfer populate", err)
	}
	stream, err := e.execIn(ctx, pop, "tar", "-c", "-f", "-", "-C", WorkDir, ".")
	if err != nil {
		return "", stepErrorf("transfer measure", err)
	}
	digest, err := WorktreeDigest(strings.NewReader(stream.Stdout))
	if err != nil {
		return "", stepErrorf("transfer measure", err)
	}
	return digest, nil
}
