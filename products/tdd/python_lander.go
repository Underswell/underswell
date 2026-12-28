package tdd

import (
	"encoding/json"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// PythonLander is the one-step product of a Python project (the Rust lander's form): a quoted entry that may change
// existing tests, which an open Python entry cannot. It writes the whole worktree under the expected-files gate, runs
// the approved observer-python on the Python profile's approved image, keeps the set's start step.
func PythonLander() product.Product {
	var argv []string
	for _, c := range product.Approved() {
		if c.Name == "observer-python" {
			argv = c.Argv
		}
	}
	return product.Product{
		Name:         "deckhand-python",
		Key:          "deckhand-python",
		ImageProfile: Python().Image,
		Roles:        []product.Role{{Name: "developer"}},
		StartStep:    &product.StartStep{Command: "module-seed"},
		Input:        PythonLanderInput(),
		Tools: []product.Tool{{Name: "observer-python", Argv: argv, Timeout: Timeout, OutputCap: OutputCap,
			Kind: KindTestResult, Subject: SubjectTest, Result: ResultFor(argv, PythonPinVersion)}},
		Kinds: []product.Kind{{Name: KindTestResult, Decode: func(raw json.RawMessage) error { _, err := Decode(raw); return err }, Agree: agree}, ManifestKind(), ExpectedBriefKind()},
		Gates: []product.Gate{{Name: "exit-zero", Kind: KindTestResult, Judge: exitZero}},
		Workflow: []product.Step{{
			Role: "developer", Tools: []string{"observer-python"}, Gates: []string{"exit-zero"}, StartTree: true, SetGates: []string{GateExpectedFiles},
			Inputs: []string{product.InputInstruction}, Writes: []string{writepaths.All},
		}},
		StartTree: StartManifest(), FinalTree: FinalManifest(),
		Brief:    &product.Brief{Kind: KindExpectedFiles, Subject: SubjectExpectedFiles, Encode: encodePythonExpectedBrief},
		SetGates: []product.SetGate{ExpectedFilesGate()},
	}
}
