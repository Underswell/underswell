package tdd

import (
	"encoding/json"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// ReactLander is the one-step product of a React project (the Rust lander's form): a quoted entry that may change
// existing tests, which an open React entry cannot. A task of expected files writes the whole worktree under the
// expected-files gate; a dependency change (slice 5) writes only its manifests and is judged by the deps-files gate
// against the dependency lock this product declares. It runs the approved observer-react on the React profile's
// approved image, keeps the set's start step.
func ReactLander() product.Product {
	p, v := reactLanderOn("observer-react"), reactLanderOn("observer-react-node")
	p.Dynamic = &v // An attempt with prepared dependencies runs in the Node root
	return p
}

// reactLanderOn is the lander whose one tool is the approved command named command.
func reactLanderOn(command string) product.Product {
	var argv []string
	for _, c := range product.Approved() {
		if c.Name == command {
			argv = c.Argv
		}
	}
	return product.Product{
		Name:         "deckhand-react",
		Key:          "deckhand-react",
		ImageProfile: React().Image,
		Roles:        []product.Role{{Name: "developer"}},
		StartStep:    &product.StartStep{Command: "module-seed"},
		Input:        ReactLanderInput(),
		Tools: []product.Tool{{Name: command, Argv: argv, Timeout: Timeout, OutputCap: OutputCap,
			Kind: KindTestResult, Subject: SubjectTest, Result: ResultFor(argv, ReactPinVersion)}},
		Kinds: []product.Kind{{Name: KindTestResult, Decode: func(raw json.RawMessage) error { _, err := Decode(raw); return err }, Agree: agree}, ManifestKind(), ExpectedBriefKind()},
		Gates: []product.Gate{{Name: "exit-zero", Kind: KindTestResult, Judge: exitZero}},
		Workflow: []product.Step{{
			Role: "developer", Tools: []string{command}, Gates: []string{"exit-zero"}, StartTree: true, SetGates: []string{GateExpectedFiles, GateDepsFiles},
			Inputs: []string{product.InputInstruction}, Writes: []string{writepaths.All},
		}},
		StartTree: StartManifest(), FinalTree: FinalManifest(),
		Brief:    &product.Brief{Kind: KindExpectedFiles, Subject: SubjectExpectedFiles, Encode: encodeReactBrief, Prompt: reactDepsPrompt},
		SetGates: []product.SetGate{reactExpectedFilesGate(), DepsFilesGate()},
		DepsLock: reactDepsLock(),
	}
}
