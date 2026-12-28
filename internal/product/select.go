package product

import (
	"errors"
	"fmt"

	"underswell/internal/openresult"
)

// Set is the products one process runs.
type Set []Product

// Select is the product of a task, derived from its stored input: the one product of s whose
// CheckInput accepts raw. None or more than one is refused, so the order of s never decides. When no product takes raw as
// it is, the one whose Gradle variant takes it is selected: its control files differ, and the caller checks raw again with
// the variant of the build tool once that is known (or refuses it, where none is resolved).
func (s Set) Select(raw []byte) (Product, error) {
	var found []Product
	var errs []error
	var open error // what the open product says of an input that says it is open
	for i, p := range s {
		if err := CheckInput(p, raw); err != nil {
			err = fmt.Errorf("product %d (%s): %w", i+1, p.Name, err)
			if p.Open && openresult.IsOpenInput(raw) {
				open = err
			}
			errs = append(errs, err)
			continue
		}
		found = append(found, p)
	}
	if len(found) == 0 {
		for _, p := range s {
			if g := p.ForDynamic().Gradle; g != nil && CheckInput(*g, raw) == nil {
				found = append(found, p)
			}
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		if open != nil {
			errs = []error{open}
		}
		return Product{}, fmt.Errorf("no product takes the input: %w", errors.Join(errs...))
	}
	return Product{}, fmt.Errorf("%d products take the input", len(found))
}

// SelectStored is Select for a task that is already stored: when no product of s takes raw, the one of known does.
// known are the products that this process reads and places and never creates, those of the open mode.
func (s Set) SelectStored(known Set, raw []byte) (Product, error) {
	p, err := s.Select(raw)
	if err != nil {
		if q, kerr := known.Select(raw); kerr == nil {
			return q, nil
		}
	}
	return p, err
}
