package product

import (
	"encoding/json"
	"slices"

	"underswell/internal/sandbox"
)

// StartTree is set by a product whose first step asks for its starting tree. The engine reads the
// tree once, after the base commit's check and before any identity container exists, and records it
// as one entry of Kind and Subject. No agent, prompt, task text or product input reaches it.
type StartTree struct {
	Kind, Subject string // the ledger kind (the product's own) and subject of the entry
	// Encode turns the tree the engine read into the entry's payload. It is pure: no I/O, no clock.
	Encode func(sandbox.Tree) (json.RawMessage, error)
}

// ReadsStartTree reports whether step (from 0) asks the engine to read its starting tree.
func (p Product) ReadsStartTree(step int) bool {
	return step >= 0 && step < len(p.Workflow) && p.Workflow[step].StartTree
}

// checkStartTree reports, through bad, a later step that asks for the starting tree, a step that
// asks when the product records none, a registration no step asks for, and a registration that
// names no kind of p (or a core kind), or lacks its subject or its encoder.
func checkStartTree(p Product, reserved []string, bad func(format string, args ...any)) {
	asked := false
	for i, s := range p.Workflow {
		switch {
		case !s.StartTree:
		case i > 0:
			bad("step %d asks for the starting tree; only the first step may", i+1)
		case p.StartTree == nil:
			bad("step 1 asks for the starting tree, which the product does not record")
		default:
			asked = true
		}
	}
	st := p.StartTree
	if st == nil {
		return
	}
	if !asked {
		bad("the product records a starting tree that no step asks for")
	}
	if slices.Contains(reserved, st.Kind) || !slices.ContainsFunc(p.Kinds, func(k Kind) bool { return k.Name == st.Kind }) {
		bad("the starting tree records kind %q, which the product does not register", st.Kind)
	}
	if st.Subject == "" {
		bad("the starting tree has no subject")
	}
	if st.Encode == nil {
		bad("the starting tree has no Encode")
	}
}
