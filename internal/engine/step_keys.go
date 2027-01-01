package engine

import "underswell/internal/storage"

// StepKeys is the assignment key of each step of the product that takes a stored input, in the workflow's order: what
// a removal of a model asks of a task that may still go on (storage.Steps).
func (e *Engine) StepKeys(productInput []byte) ([]storage.AssignmentKey, error) {
	p, err := e.productOf(Task{ProductInput: productInput})
	if err != nil {
		return nil, err
	}
	keys := make([]storage.AssignmentKey, len(p.Workflow))
	for i := range p.Workflow {
		if keys[i], err = keyOf(p, i+1); err != nil {
			return nil, err
		}
	}
	return keys, nil
}
