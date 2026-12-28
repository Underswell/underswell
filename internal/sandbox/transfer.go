package sandbox

import (
	"context"
	"fmt"
	"strings"
)

// Transfer is the retained object volume out of one predecessor attempt (data-flow contract
// row 39): the bare repository TransferRepo, whose only ref is PinnedRef at Commit.
type Transfer struct {
	Predecessor string
	Volume      string // uw-<predecessor>-transfer
	Commit      string // the accepted final commit the pinned ref names
}

// objects is the transfer as an engine-owned object volume.
func (s TransferSpec) objects() objectVolume {
	return objectVolume{kind: "transfer", label: LabelTransfer, attempt: s.Predecessor, volume: s.Volume,
		container: s.CopyContainer(), repo: TransferRepo}
}

// Transfer copies the accepted commit's objects out of the predecessor's worktree, before its
// teardown, through retain: it refuses a destination that already exists, or any volume that
// already carries the predecessor's transfer label (case 6: not this transfer's, left alone and
// named). On any failure what it created is destroyed; on success only the volume remains.
func (e *Engine) Transfer(ctx context.Context, sb *Sandbox, commit string) (Transfer, error) {
	if !commitPattern.MatchString(commit) {
		return Transfer{}, fmt.Errorf("accepted commit %q is not a 40-character commit digest", commit)
	}
	spec := NewTransferSpec(sb.AttemptID, e.Image)
	prepare, err := TransferPrepareArgs(spec, e.Checker)
	if err != nil {
		return Transfer{}, err
	}
	run, err := TransferCopyArgs(spec, e.Checker)
	if err != nil {
		return Transfer{}, err
	}
	if err := e.retain(ctx, spec.objects(), prepare, run, commit); err != nil {
		return Transfer{}, err
	}
	return Transfer{Predecessor: spec.Predecessor, Volume: spec.Volume, Commit: commit}, nil
}

// DestroyTransfer removes the predecessor's copy container and its transfer volume through the
// one cleanup tool, and checks that neither is left. When any volume other than the derived
// uw-<predecessor>-transfer carries the predecessor's label (a session volume included), the
// ownership is ambiguous: it removes nothing and names those volumes (addendum case 6).
func (e *Engine) DestroyTransfer(ctx context.Context, predecessor string) error {
	if !ValidAttemptID(predecessor) {
		return fmt.Errorf("attempt id %q is not valid", predecessor)
	}
	return e.destroyObjects(ctx, NewTransferSpec(predecessor, e.Image).objects())
}

// UnresolvedTransfersError names the volumes labelled uw.transfer that resolve to no single
// attempt: a label value that is no attempt id, a name that is not its predecessor's derived name,
// or a predecessor whose label is on more than its derived volume (every volume of that predecessor
// is named). The recovery leaves them alone and reports them (case 6).
type UnresolvedTransfersError struct{ Names []string }

func (u *UnresolvedTransfersError) Error() string {
	return "transfer volumes that resolve to no single attempt are left alone: " + strings.Join(u.Names, ", ")
}

// TransferVolumes lists the transfer volume of each predecessor attempt that has exactly its
// derived volume under its label. Everything else labelled uw.transfer is left out of the map and
// named in an *UnresolvedTransfersError, returned with the map of what did resolve.
func (e *Engine) TransferVolumes(ctx context.Context) (map[string]string, error) {
	out, unresolved, err := e.objectVolumes(ctx, "transfer", LabelTransfer, TransferVolume)
	if err != nil {
		return nil, err
	}
	if len(unresolved) > 0 {
		return out, &UnresolvedTransfersError{Names: unresolved}
	}
	return out, nil
}
