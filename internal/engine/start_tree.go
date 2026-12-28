package engine

import (
	"context"
	"errors"

	"underswell/internal/evidence"
)

// recordStartTree records the starting tree the sandbox read for a step that asks: the product's
// encoder gets only the tree, read right after the base commit's check and bound to it; the payload
// is decoded by the kind's strict decoder and appended to the attempt's ledger here, after the
// observer pin and before the agent. A tree that was not read or cannot be recorded errors the
// attempt here, so no agent starts. The read's measure goes to the engine's log.
func (e *Engine) recordStartTree(ctx context.Context, a *attempt) error {
	if !a.prod.ReadsStartTree(a.step - 1) {
		return nil
	}
	tree := a.sb.StartTree
	if tree == nil {
		return errors.New("the sandbox read no starting tree")
	}
	st := a.prod.StartTree
	raw, err := st.Encode(*tree)
	if err != nil {
		return err
	}
	if err := a.decode(st.Kind, raw); err != nil {
		return err
	}
	entry, err := evidence.NewEntry(st.Kind, st.Subject, raw)
	if err != nil {
		return err
	}
	if err := e.appendRecord(ctx, a, entry); err != nil {
		return err
	}
	e.logf("start tree (actor: engine): attempt %s read %d files at %s, %d bytes of stream in %v", a.id, len(tree.Files), tree.Commit, tree.StreamBytes, tree.Elapsed)
	return nil
}
