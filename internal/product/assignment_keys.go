package product

import (
	"errors"
	"fmt"

	"underswell/internal/models"
)

// The model assignment keys of a product set, one per step of each product's workflow, its Key and the
// step's role.

// AssignmentKeys is every (Key, role) of the set's workflows, in the set's order. A key that two
// products share appears twice, so that CheckKeys refuses it.
func (s Set) AssignmentKeys() []models.Key {
	var keys []models.Key
	for _, p := range s {
		if p.Open { // it runs on the assignment of the workflow whose key it shares
			continue
		}
		for _, st := range p.Workflow {
			keys = append(keys, models.Key{Product: p.Key, Role: st.Role})
		}
	}
	return keys
}

// CheckKeys refuses no key at all, a key without a product or without a role, and a key named twice
// (a set where two products share a key is refused).
func CheckKeys(keys []models.Key) error {
	if len(keys) == 0 {
		return errors.New("the product set has no model assignment key")
	}
	seen := map[models.Key]bool{}
	for _, k := range keys {
		switch {
		case k.Product == "" || k.Role == "":
			return fmt.Errorf("product %q, role %q: a model assignment key needs a product key and a role", k.Product, k.Role)
		case seen[k]:
			return fmt.Errorf("product %q, role %q: the product set names this key twice", k.Product, k.Role)
		}
		seen[k] = true
	}
	return nil
}
