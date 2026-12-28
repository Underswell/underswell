package tdd

import (
	"encoding/json"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// CSharpLander is the one-step product of a C# project (the Rust lander's form): a quoted entry that may change
// existing tests, which an open C# entry cannot. It writes the whole worktree under the expected-files gate, runs the
// approved observer-csharp on the C# profile's approved image, keeps the set's start step.
func CSharpLander() product.Product {
	p, v := csharpLanderOn("observer-csharp"), csharpLanderOn("observer-csharp-pk")
	p.Dynamic = &v // An attempt with prepared dependencies runs observer-csharp-pk
	return p
}

// csharpLanderOn is the lander whose one tool is the approved command named command.
func csharpLanderOn(command string) product.Product {
	var argv []string
	for _, c := range product.Approved() {
		if c.Name == command {
			argv = c.Argv
		}
	}
	return product.Product{
		Name:         "deckhand-csharp",
		Key:          "deckhand-csharp",
		ImageProfile: CSharp().Image,
		Roles:        []product.Role{{Name: "developer"}},
		StartStep:    &product.StartStep{Command: "module-seed"},
		Input:        CSharpLanderInput(),
		Tools: []product.Tool{{Name: command, Argv: argv, Timeout: Timeout, OutputCap: OutputCap,
			Kind: KindTestResult, Subject: SubjectTest, Result: ResultFor(argv, CSharpPinVersion)}},
		Kinds: []product.Kind{{Name: KindTestResult, Decode: func(raw json.RawMessage) error { _, err := Decode(raw); return err }, Agree: agree}, ManifestKind(), ExpectedBriefKind()},
		Gates: []product.Gate{{Name: "exit-zero", Kind: KindTestResult, Judge: exitZero}},
		Workflow: []product.Step{{
			Role: "developer", Tools: []string{command}, Gates: []string{"exit-zero"}, StartTree: true, SetGates: []string{GateExpectedFiles},
			Inputs: []string{product.InputInstruction}, Writes: []string{writepaths.All},
		}},
		StartTree: StartManifest(), FinalTree: FinalManifest(),
		Brief:    &product.Brief{Kind: KindExpectedFiles, Subject: SubjectExpectedFiles, Encode: encodeCSharpExpectedBrief},
		SetGates: []product.SetGate{ExpectedFilesGate()},
	}
}
