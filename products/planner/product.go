package planner

import (
	"encoding/json"
	"time"

	"underswell/internal/product"
	"underswell/products/tdd"
)

// Product is the Planner product, not in the product set: it reads the plan files whatever the project's language,
// CheckFiles judges them in the engine. A4r3: 45 minutes. Its step reads the starting tree, TDD's start manifest,
// which the plan-base set gate reads.
func Product() product.Product {
	var argv []string
	for _, c := range product.Approved() {
		if c.Name == ToolPlanFiles {
			argv = c.Argv
		}
	}
	return product.Product{
		Name:       "planner",
		Key:        "planner",
		StartStep:  tdd.Product().StartStep, // one per set (internal/engine/engine.go:331-337)
		RunTimeout: 45 * time.Minute,
		Roles:      []product.Role{{Name: "planner"}},
		Input:      TaskInput(),
		Brief:      Brief(), // the Planner preamble
		Tools: []product.Tool{{Name: ToolPlanFiles, Argv: argv, Timeout: tdd.Timeout, OutputCap: tdd.OutputCap,
			Kind: KindPlanFiles, Subject: SubjectPlanFiles, Result: planFilesResult}},
		Kinds: []product.Kind{{Name: KindPlanFiles, Decode: func(raw json.RawMessage) error { _, err := decodePlanFiles(raw); return err }, Agree: agreePlanFiles},
			tdd.ManifestKind()},
		Gates:     []product.Gate{{Name: GatePlanCheck, Kind: KindPlanFiles, Judge: planCheck}},
		StartTree: tdd.StartManifest(),
		SetGates:  []product.SetGate{PlanBaseGate()},
		Workflow: []product.Step{{
			Role: "planner", Tools: []string{ToolPlanFiles}, Gates: []string{GatePlanCheck}, StartTree: true, SetGates: []string{GatePlanBase},
			Inputs: []string{product.InputInstruction},
			Writes: []string{"plans/"},
		}},
	}
}
