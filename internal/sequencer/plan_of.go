package sequencer

import "underswell/internal/product"

// PlanOfSet is the Config.PlanOf of a product set: the plan that the product selected by a task's
// input asks to run, if any.
func PlanOfSet(ps product.Set) func(input []byte) (string, bool) {
	return func(input []byte) (string, bool) {
		p, err := ps.Select(input)
		if err != nil || p.Input == nil || p.Input.PlanOf == nil {
			return "", false
		}
		return p.Input.PlanOf(input)
	}
}
