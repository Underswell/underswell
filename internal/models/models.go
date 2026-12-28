// Package models names each runtime's approved catalog: every model of it is selectable, as an exact
// full ID; no model family is forbidden. Aliases and the rest are refused.
package models

import "fmt"

// Allowed returns the Claude runtime's approved catalog, in the order; the first is the default.
// Each entry is a full model ID, and every entry is selectable.
func Allowed() []string {
	return []string{"claude-haiku-5-5", "claude-sonnet-5-5", "claude-sonnet-5-6", "claude-opus-5-5", "claude-opus-5-6", "claude-fable-5-2"}
}

// Validate accepts only an exact full ID from Allowed. Aliases such as "fable",
// "opus" or "sonnet", empty strings, case or whitespace variants and every other
// ID are rejected.
func Validate(id string) error {
	for _, allowed := range Allowed() {
		if id == allowed {
			return nil
		}
	}
	return fmt.Errorf("model %q is not an allowed full model ID", id)
}
