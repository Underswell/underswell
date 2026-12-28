package prep

import (
	"errors"
	"strings"

	"underswell/internal/toolchain"
)

// Diagnostic is a named diagnostic: a stable name for the console and the ledger, its stage, and the text the
// project's owner reads.
type Diagnostic struct{ Name, Stage, Text string }

// Diagnose names the refusal err of a stage. A refused Python lock is lock-refused by its type. A toolchain refusal is a policy refusal when the policy is why, else a
// resolution refusal; a refusal of any other stage that says no space was left is no-space; any other refusal is
// named by its stage's classes, and stage-failed when none matches.
func Diagnose(stage string, err error) Diagnostic {
	text := err.Error()
	for _, p := range []string{"toolimage: ", "prep: ", "toolchain: "} {
		text = strings.TrimPrefix(text, p)
	}
	var lock *lockError
	if errors.As(err, &lock) {
		return Diagnostic{"lock-refused", stage, text + "; change the lock file it names"}
	}
	var ref *toolchain.Refusal
	switch {
	// A Gradle refusal is known by how it starts: the path of a declaring file is in it and may hold any word.
	case errors.As(err, &ref) && (strings.HasPrefix(ref.Why, "this release cannot prepare Gradle ") || strings.HasPrefix(ref.Why, "Gradle ")):
		return Diagnostic{"resolution-refused", stage, text + "; change the file and line it names"}
	case errors.As(err, &ref) && strings.Contains(ref.Why, "policy"):
		return Diagnostic{"policy-refused", stage, text + "; the owner may change the toolchain policy"}
	case errors.As(err, &ref):
		return Diagnostic{"resolution-refused", stage, text + "; change the file and line it names"}
	}
	if stage != StageResolve && OutOfSpace(err.Error()) {
		return Diagnostic{NoSpace, stage, text + "; " + NoSpaceHint}
	}
	for _, c := range classes {
		if c.stage == stage && strings.Contains(err.Error(), c.mark) {
			return Diagnostic{c.name, stage, text + "; " + c.hint}
		}
	}
	return Diagnostic{stage + "-failed", stage, text}
}
