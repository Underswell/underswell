package models

import "fmt"

// CodexProposed returns the models the product's Codex CLI may be asked to run in the offline proof: the entries
// of the pinned CLI's bundled catalog (Codex 0.174.0, `codex debug models --bundled`) that are listed to users,
// minus the hidden entries and the "-latest" aliases; no entry is left out by family. Every entry is selectable
// as an exact full ID.
func CodexProposed() []string {
	return []string{
		"gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-sol", "gpt-6.1-terra", "gpt-6-astra", "gpt-6-sol", "gpt-6-luna",
		"gpt-5.6-sol", "gpt-5.6-terra", "gpt-5.6-luna", "gpt-5.5",
	}
}

// ValidateCodexProduct accepts only an exact full ID from CodexProposed.
func ValidateCodexProduct(id string) error {
	for _, allowed := range CodexProposed() {
		if id == allowed {
			return nil
		}
	}
	return fmt.Errorf("model %q is not a proposed full model ID of the product's Codex", id)
}

// CodexLadder is the ordered defaults of the product's Codex runtime: gpt-6-luna, then gpt-5.6-luna. It is
// not a limit: every model of CodexProposed is selectable.
func CodexLadder() []string { return []string{"gpt-6-luna", "gpt-5.6-luna"} }

// ValidateCodexLadder accepts only an exact full ID from CodexLadder.
func ValidateCodexLadder(id string) error {
	for _, allowed := range CodexLadder() {
		if id == allowed {
			return nil
		}
	}
	return fmt.Errorf("model %q is not on the Codex ladder", id)
}
