package models

import "fmt"

// OpenCodeLadder is the OpenCode runtime's approved catalog and ordered defaults (route R-D; the
// one-entry ladder): exactly one model, OpenCode's own provider "opencode" with Claude Sonnet 5.5,
// the same model as the Claude catalog's claude-sonnet-5-5. The ID is the CLI's provider/model
// string, measured in the pinned 1.19.6 bundle and in the live catalog of 2026-12-13. There is no
// alias, no "latest", no fallback and no second model: a later model is a new owner answer.
func OpenCodeLadder() []string { return []string{"opencode/claude-sonnet-5-5"} }

// ValidateOpenCode accepts only an exact full ID of OpenCodeLadder: no other provider prefix, no
// bare model ID, no alias, case or whitespace variant.
func ValidateOpenCode(id string) error {
	for _, allowed := range OpenCodeLadder() {
		if id == allowed {
			return nil
		}
	}
	return fmt.Errorf("model %q is not on the OpenCode ladder", id)
}
