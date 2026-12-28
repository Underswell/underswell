package engine

import (
	"fmt"

	"underswell/internal/evidence"
	"underswell/internal/sandbox"
)

// finalTree is the entry of the candidate's manifest for a product that records one: the snapshot's
// manifest, from the stream the snapshot already read, bound to its commit and content digest,
// encoded by the product and decoded by its kind's strict decoder. An attempt with no snapshot, or
// a product that records none, has none (ok is false).
func (e *Engine) finalTree(a *attempt) (entry evidence.Entry, ok bool, err error) {
	ft := a.prod.FinalTree
	if ft == nil || a.snapshot == nil {
		return evidence.Entry{}, false, nil
	}
	snap := a.snapshot
	raw, err := ft.Encode(sandbox.Tree{Commit: snap.Commit, Files: snap.Files, Digest: snap.ContentDigest})
	if err == nil {
		err = a.decode(ft.Kind, raw)
	}
	if err == nil {
		entry, err = evidence.NewEntry(ft.Kind, ft.Subject, raw)
	}
	if err != nil {
		return evidence.Entry{}, false, fmt.Errorf("final tree: %w", err)
	}
	return entry, true, nil
}
