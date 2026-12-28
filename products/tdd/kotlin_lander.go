package tdd

import (
	"encoding/json"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// KotlinLander is the one-step product of a Kotlin project (the Rust lander's form): a quoted entry that may change
// existing tests, which an open Kotlin entry cannot. It writes the whole worktree under the expected-files gate, runs
// the approved observer-kotlin (observer-kotlin-gradle for a Gradle build) on the Kotlin profile's approved image,
// keeps the set's start step.
func KotlinLander() product.Product {
	p, v := kotlinLanderOn("observer-kotlin"), kotlinLanderOn("observer-kotlin-gradle")
	p.Gradle = &v // An attempt whose resolved build tool is gradle runs observer-kotlin-gradle (observer-kotlin runs Maven)
	return p
}

// kotlinLanderOn is the lander whose one tool is the approved command named command.
func kotlinLanderOn(command string) product.Product {
	var argv []string
	for _, c := range product.Approved() {
		if c.Name == command {
			argv = c.Argv
		}
	}
	return product.Product{
		Name:         "deckhand-kotlin",
		Key:          "deckhand-kotlin",
		ImageProfile: Kotlin().Image,
		Roles:        []product.Role{{Name: "developer"}},
		StartStep:    &product.StartStep{Command: "module-seed"},
		Input:        KotlinLanderInput(),
		Tools: []product.Tool{{Name: command, Argv: argv, Timeout: Timeout, OutputCap: OutputCap,
			Kind: KindTestResult, Subject: SubjectTest, Result: ResultFor(argv, KotlinPinVersion)}},
		Kinds: []product.Kind{{Name: KindTestResult, Decode: func(raw json.RawMessage) error { _, err := Decode(raw); return err }, Agree: agree}, ManifestKind(), ExpectedBriefKind()},
		Gates: []product.Gate{{Name: "exit-zero", Kind: KindTestResult, Judge: exitZero}},
		Workflow: []product.Step{{
			Role: "developer", Tools: []string{command}, Gates: []string{"exit-zero"}, StartTree: true, SetGates: []string{GateExpectedFiles},
			Inputs: []string{product.InputInstruction}, Writes: []string{writepaths.All},
		}},
		StartTree: StartManifest(), FinalTree: FinalManifest(),
		Brief:    &product.Brief{Kind: KindExpectedFiles, Subject: SubjectExpectedFiles, Encode: encodeKotlinExpectedBrief},
		SetGates: []product.SetGate{ExpectedFilesGate()},
	}
}
