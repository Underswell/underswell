package tdd

import (
	"encoding/json"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// AngularLander is Go's one-step product for Angular: it writes under expected-files, control files included (a rule
// that binds the Angular TDD task only), runs observer-angular, keeps Go's image and start step (one per set).
func AngularLander() product.Product {
	p, v := angularLanderOn("observer-angular"), angularLanderOn("observer-angular-node")
	p.Dynamic = &v // An attempt with prepared dependencies runs in the Node root
	return p
}

// angularLanderOn is the lander whose one tool is the approved command named command.
func angularLanderOn(command string) product.Product {
	var argv []string
	for _, c := range product.Approved() {
		if c.Name == command {
			argv = c.Argv
		}
	}
	return product.Product{
		Name:      "deckhand-angular",
		Key:       "deckhand-angular",
		Ecosystem: "node", // an Angular project is a node project
		Roles:     []product.Role{{Name: "developer"}},
		StartStep: &product.StartStep{Command: "module-seed"},
		Input:     AngularLanderInput(),
		Tools: []product.Tool{{Name: command, Argv: argv, Timeout: Timeout, OutputCap: OutputCap,
			Kind: KindTestResult, Subject: SubjectTest, Result: ResultFor(argv, AngularPinVersion)}},
		Kinds: []product.Kind{{Name: KindTestResult, Decode: func(raw json.RawMessage) error { _, err := Decode(raw); return err }, Agree: agree}, ManifestKind(), ExpectedBriefKind()},
		Gates: []product.Gate{{Name: "exit-zero", Kind: KindTestResult, Judge: noSpaceFirst(exitZero)}},
		Workflow: []product.Step{{
			Role: "developer", Tools: []string{command}, Gates: []string{"exit-zero"}, StartTree: true, SetGates: []string{GateExpectedFiles},
			Inputs: []string{product.InputInstruction}, Writes: []string{writepaths.All},
		}},
		StartTree: StartManifest(), FinalTree: FinalManifest(),
		Brief:    &product.Brief{Kind: KindExpectedFiles, Subject: SubjectExpectedFiles, Encode: encodeAngularExpectedBrief},
		SetGates: []product.SetGate{ExpectedFilesGate()},
	}
}
