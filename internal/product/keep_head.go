package product

import "slices"

// checkKeepHead: KeepHead is the role of the one later step whose run may end at its predecessor's head (keep-head);
// empty allows none. It is no Step field, so a workflow's digest stays the same. It must name a step after the first
// that takes its predecessor.
func checkKeepHead(p Product, bad func(string, ...any)) {
	if p.KeepHead == "" {
		return
	}
	for i, s := range p.Workflow {
		if s.Role == p.KeepHead {
			if i == 0 || !slices.Contains(s.Inputs, InputPredecessor) {
				bad("keep-head role %q is not a later step that takes its predecessor", p.KeepHead)
			}
			return
		}
	}
	bad("keep-head role %q is in no step", p.KeepHead)
}
