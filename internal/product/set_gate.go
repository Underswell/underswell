package product

import (
	"encoding/json"
	"slices"
)

// SetGate is a gate that judges a step across the task's settled steps. It is pure: it gets a
// bounded set of resolved values that the verifier loaded through the settled read port, and never
// opens a file, fetches a record or runs a command.
type SetGate struct {
	Name  string
	Judge func(SetFacts) Judgment
}

// SetFacts is what a set gate judges: the task, the judged attempt as settled (its whole ledger, no
// verdict yet), every earlier phase of that task settled with its verdict, in order, and the
// verifier's re-run (nil when none completed).
type SetFacts struct {
	TaskID       string
	Phase        SettledPhase
	Predecessors []SettledPhase
	Rerun        *RerunFacts
}

// RerunFacts is the verifier's independent re-run of the product's tool on the candidate snapshot:
// its result payload, its kept standard output, the image it ran in and the digest of the binary
// that ran it (the engine's own, read once at start).
type RerunFacts struct {
	Payload                   json.RawMessage
	Stdout                    []byte
	ImageDigest, BinaryDigest string
}

// HasSetGates reports whether p registers a set gate.
func (p Product) HasSetGates() bool { return len(p.SetGates) > 0 }

// checkSetGates reports a set gate with no judge, and one that no step applies.
func checkSetGates(p Product, bad func(format string, args ...any)) {
	for _, g := range p.SetGates {
		if g.Judge == nil {
			bad("set gate %q has no judge", g.Name)
		}
		if !slices.ContainsFunc(p.Workflow, func(s Step) bool { return slices.Contains(s.SetGates, g.Name) }) {
			bad("set gate %q is in no step", g.Name)
		}
	}
}

// checkStepSetGates reports a set gate step n applies that the product does not register, or
// applies twice.
func checkStepSetGates(n int, names []string, gates []SetGate, bad func(string, ...any)) {
	for i, name := range names {
		switch {
		case !slices.ContainsFunc(gates, func(g SetGate) bool { return g.Name == name }):
			bad("step %d applies set gate %q, which the product does not register", n, name)
		case slices.Contains(names[:i], name):
			bad("step %d applies set gate %q twice", n, name)
		}
	}
}
