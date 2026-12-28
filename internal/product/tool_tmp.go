package product

import "underswell/internal/sandbox"

// checkToolTmp: ToolTmp is the /tmp size of the product's sandbox and verifier containers, "<n>m" or "<n>g" by the
// sandbox's rule (sandbox.ToolTmpfsFor); empty is the installation's. It is no Step field, so a workflow's digest stays
// the same.
func checkToolTmp(p Product, bad func(string, ...any)) {
	if p.ToolTmp == "" {
		return
	}
	if _, err := sandbox.ToolTmpfsFor(p.ToolTmp); err != nil {
		bad("product %q: %v", p.Name, err)
	}
}
