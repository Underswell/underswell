package tdd

import (
	"encoding/json"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// JavaLander is the one-step product of a Java project (the Rust lander's form): a quoted entry that may change
// existing tests, which an open Java entry cannot. It writes the whole worktree under the expected-files gate, runs
// the approved observer-java (observer-java-gradle for a Gradle build) on the Java profile's approved image, keeps the
// set's start step.
func JavaLander() product.Product {
	p, v := javaLanderOn("observer-java"), javaLanderOn("observer-java-gradle")
	p.Gradle = &v // An attempt whose resolved build tool is gradle runs observer-java-gradle
	return p
}

// javaLanderOn is the lander whose one tool is the approved command named command.
func javaLanderOn(command string) product.Product {
	var argv []string
	for _, c := range product.Approved() {
		if c.Name == command {
			argv = c.Argv
		}
	}
	return product.Product{
		Name:         "deckhand-java",
		Key:          "deckhand-java",
		ImageProfile: Java().Image,
		Roles:        []product.Role{{Name: "developer"}},
		StartStep:    &product.StartStep{Command: "module-seed"},
		Input:        JavaLanderInput(),
		Tools: []product.Tool{{Name: command, Argv: argv, Timeout: Timeout, OutputCap: OutputCap,
			Kind: KindTestResult, Subject: SubjectTest, Result: ResultFor(argv, JavaPinVersion)}},
		Kinds: []product.Kind{{Name: KindTestResult, Decode: func(raw json.RawMessage) error { _, err := Decode(raw); return err }, Agree: agree}, ManifestKind(), ExpectedBriefKind()},
		Gates: []product.Gate{{Name: "exit-zero", Kind: KindTestResult, Judge: exitZero}},
		Workflow: []product.Step{{
			Role: "developer", Tools: []string{command}, Gates: []string{"exit-zero"}, StartTree: true, SetGates: []string{GateExpectedFiles},
			Inputs: []string{product.InputInstruction}, Writes: []string{writepaths.All},
		}},
		StartTree: StartManifest(), FinalTree: FinalManifest(),
		Brief:    &product.Brief{Kind: KindExpectedFiles, Subject: SubjectExpectedFiles, Encode: encodeJavaExpectedBrief},
		SetGates: []product.SetGate{ExpectedFilesGate()},
	}
}
