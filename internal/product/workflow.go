package product

import (
	"slices"

	"underswell/internal/writepaths"
)

// checkWorkflow reports, through bad, every way p's workflow is not a fixed, ordered run of its
// roles: each role takes exactly one step; each step runs registered tools and applies registered
// gates, none twice, and every gate it applies judges a kind one of its tools records; every step
// takes the instruction, and every step but the first takes its predecessor's candidate; every step
// declares valid write paths.
func checkWorkflow(p Product, bad func(format string, args ...any)) {
	if len(p.Workflow) == 0 {
		bad("the product has no workflow")
		return
	}
	toolKind := map[string]string{}
	for _, t := range p.Tools {
		toolKind[t.Name] = t.Kind
	}
	gateKind := map[string]string{}
	for _, g := range p.Gates {
		gateKind[g.Name] = g.Kind
	}
	roles := map[string]bool{}
	for _, r := range p.Roles {
		roles[r.Name] = true
	}
	stepOf := map[string]int{}
	for i, s := range p.Workflow {
		n := i + 1
		switch {
		case !roles[s.Role]:
			bad("step %d names role %q, which the product does not register", n, s.Role)
		case stepOf[s.Role] != 0:
			bad("role %q is in two steps (%d and %d)", s.Role, stepOf[s.Role], n)
		default:
			stepOf[s.Role] = n
		}
		recorded := checkStepTools(n, s.Tools, toolKind, bad)
		checkStepGates(n, s, gateKind, recorded, bad)
		checkStepSetGates(n, s.SetGates, p.SetGates, bad)
		checkStepInputs(n, s.Inputs, bad)
		if err := writepaths.Check(s.Writes); err != nil {
			bad("step %d write paths: %v", n, err)
		}
	}
	for _, r := range p.Roles {
		if r.Name != "" && stepOf[r.Name] == 0 {
			bad("role %q is in no step", r.Name)
		}
	}
}

// checkStepTools checks step n's tools and returns the kinds they record.
func checkStepTools(n int, tools []string, toolKind map[string]string, bad func(string, ...any)) map[string]bool {
	if len(tools) == 0 {
		bad("step %d runs no tool", n)
	}
	recorded := map[string]bool{}
	for i, t := range tools {
		kind, ok := toolKind[t]
		switch {
		case !ok:
			bad("step %d runs tool %q, which the product does not register", n, t)
		case slices.Contains(tools[:i], t):
			bad("step %d runs tool %q twice", n, t)
		default:
			recorded[kind] = true
		}
	}
	return recorded
}

func checkStepGates(n int, s Step, gateKind map[string]string, recorded map[string]bool, bad func(string, ...any)) {
	gates := s.Gates
	if len(gates) == 0 && len(s.SetGates) == 0 {
		bad("step %d applies no gate", n)
	}
	for i, g := range gates {
		kind, ok := gateKind[g]
		switch {
		case !ok:
			bad("step %d applies gate %q, which the product does not register", n, g)
		case slices.Contains(gates[:i], g):
			bad("step %d applies gate %q twice", n, g)
		case !recorded[kind]:
			bad("step %d applies gate %q of kind %q, which none of its tools records", n, g, kind)
		}
	}
}

func checkStepInputs(n int, inputs []string, bad func(string, ...any)) {
	for i, in := range inputs {
		switch {
		case in != InputInstruction && in != InputPredecessor:
			bad("step %d requires input %q, which the core does not supply", n, in)
		case slices.Contains(inputs[:i], in):
			bad("step %d requires input %q twice", n, in)
		}
	}
	if !slices.Contains(inputs, InputInstruction) {
		bad("step %d does not take the instruction", n)
	}
	takesPredecessor := slices.Contains(inputs, InputPredecessor)
	if n == 1 && takesPredecessor {
		bad("step 1 has no predecessor")
	}
	if n > 1 && !takesPredecessor {
		bad("step %d does not take its predecessor's candidate", n)
	}
}
