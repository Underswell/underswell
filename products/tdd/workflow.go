package tdd

import (
	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// Workflow is the TDD product's workflow: the Analyst, the Developer and the Refactorer, one step
// each, in that order. Each step runs the observer and is judged by the phase gates that apply to
// its phase, as set gates over the task's settled phases; no step has a single-entry gate. The
// task's input narrows each step's writes; the Analyst reads its starting tree; every phase records
// its brief, its observer pin, its final manifest and its observation. Product, the one step of
// steps 1 to 3, is unchanged.
func Workflow() product.Product {
	p := Product()
	p.Key = "tdd"
	p.Gates = nil
	p.Kinds = append(p.Kinds, PinKind(), PhaseInputKind(), ObservationKind()) // ManifestKind is in Product()
	p.SetGates = SetGates()
	p.Input, p.Pin, p.Brief, p.Observation = TaskInput(), Pin(), Brief(), Observe()
	p.StartTree, p.FinalTree = StartManifest(), FinalManifest()
	p.Roles, p.Workflow = nil, nil
	for i, ph := range phases {
		inputs := []string{product.InputInstruction}
		if i > 0 {
			inputs = append(inputs, product.InputPredecessor)
		}
		var gates []string
		for _, g := range PhaseGates() {
			if g.Applies(ph) {
				gates = append(gates, g.Name)
			}
		}
		p.Roles = append(p.Roles, product.Role{Name: string(ph)})
		p.Workflow = append(p.Workflow, product.Step{
			Role: string(ph), Tools: []string{observerName}, SetGates: gates, Inputs: inputs,
			Writes: []string{writepaths.All}, StartTree: ph == Analyst,
		})
	}
	p.KeepHead = string(Refactorer) // refactor-unchanged
	return p
}
