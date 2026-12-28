package product

import "slices"

// checkFinalTree reports, through bad, a final tree registration that names no kind of p (or a
// core kind), lacks its subject or its encoder, or shares the starting tree's subject (the two
// would be a conflicting duplicate subject in the first phase's ledger).
func checkFinalTree(p Product, reserved []string, bad func(format string, args ...any)) {
	ft := p.FinalTree
	if ft == nil {
		return
	}
	if slices.Contains(reserved, ft.Kind) || !slices.ContainsFunc(p.Kinds, func(k Kind) bool { return k.Name == ft.Kind }) {
		bad("the final tree records kind %q, which the product does not register", ft.Kind)
	}
	if ft.Subject == "" {
		bad("the final tree has no subject")
	}
	if p.StartTree != nil && ft.Subject == p.StartTree.Subject {
		bad("the final tree's subject %q is the starting tree's", ft.Subject)
	}
	if ft.Encode == nil {
		bad("the final tree has no Encode")
	}
}
