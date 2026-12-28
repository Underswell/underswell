package tdd

import (
	"encoding/json"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// RustLander is the one-step product of a Rust project: a quoted entry that may change existing tests, which an open
// Rust entry cannot. It writes the whole worktree under the expected-files gate, runs the approved observer-rust on the
// Rust profile's approved image, keeps the set's start step.
func RustLander() product.Product {
	var argv []string
	for _, c := range product.Approved() {
		if c.Name == "observer-rust" {
			argv = c.Argv
		}
	}
	return product.Product{
		Name:         "deckhand-rust",
		Key:          "deckhand-rust",
		ImageProfile: Rust().Image,
		Roles:        []product.Role{{Name: "developer"}},
		StartStep:    &product.StartStep{Command: "module-seed"},
		Input:        RustLanderInput(),
		Tools: []product.Tool{{Name: "observer-rust", Argv: argv, Timeout: Timeout, OutputCap: OutputCap,
			Kind: KindTestResult, Subject: SubjectTest, Result: ResultFor(argv, RustPinVersion)}},
		Kinds: []product.Kind{{Name: KindTestResult, Decode: func(raw json.RawMessage) error { _, err := Decode(raw); return err }, Agree: agree}, ManifestKind(), ExpectedBriefKind()},
		Gates: []product.Gate{{Name: "exit-zero", Kind: KindTestResult, Judge: exitZero}},
		Workflow: []product.Step{{
			Role: "developer", Tools: []string{"observer-rust"}, Gates: []string{"exit-zero"}, StartTree: true, SetGates: []string{GateExpectedFiles},
			Inputs: []string{product.InputInstruction}, Writes: []string{writepaths.All},
		}},
		StartTree: StartManifest(), FinalTree: FinalManifest(),
		Brief:    &product.Brief{Kind: KindExpectedFiles, Subject: SubjectExpectedFiles, Encode: encodeRustExpectedBrief},
		SetGates: []product.SetGate{ExpectedFilesGate()},
	}
}
