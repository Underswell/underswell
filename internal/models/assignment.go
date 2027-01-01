package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// One model assignment entry, its runtime, product, role, exact model and effort.
type Entry struct{ Runtime, Product, Role, Model, Effort string }

// ClaudeEfforts is the Claude runtime's measured --effort list (H1, 2026-12-02: the pinned CLI 2.1.319
// lists low, medium, high, xhigh and max, and runs on at its own default with a warning for any other
// value, so the list is checked here). A Claude entry's effort is "" (no --effort, recorded as "") or
// one of these.
func ClaudeEfforts() []string { return []string{"low", "medium", "high", "xhigh", "max"} }

// Key is one role of a product in a product set.
type Key struct{ Product, Role string }

// ValidateEntry checks the form of one entry's name for its own runtime and its verified effort list. The store
// checks that the name is in the person's list. A1a: checked against the entry's own runtime. (checked)
func ValidateEntry(e Entry) error {
	prefix := fmt.Sprintf("runtime %q, product %q, role %q: ", e.Runtime, e.Product, e.Role)
	if e.Product == "" {
		return fmt.Errorf("%sproduct must not be empty", prefix)
	}
	if e.Role == "" {
		return fmt.Errorf("%srole must not be empty", prefix)
	}
	switch e.Runtime {
	case "codex":
		if err := ValidateName("codex", e.Model); err != nil {
			return fmt.Errorf("%s%w", prefix, err)
		}
		if e.Effort != "medium" && e.Effort != "high" {
			return fmt.Errorf("%seffort %q must be medium or high", prefix, e.Effort)
		}
	case "opencode":
		// The one-entry ladder, with no --variant (the CLI's default).
		if err := ValidateName("opencode", e.Model); err != nil {
			return fmt.Errorf("%s%w", prefix, err)
		}
		if e.Effort != "" {
			return fmt.Errorf("%seffort %q must be empty: the OpenCode runtime passes no --variant", prefix, e.Effort)
		}
	case "copilot":
		if err := ValidateName("copilot", e.Model); err != nil {
			return fmt.Errorf("%s%w", prefix, err)
		}
		if e.Effort != "" {
			return fmt.Errorf("%seffort %q must be empty: the Copilot runtime passes none", prefix, e.Effort)
		}
	case "claude":
		if err := ValidateName("claude", e.Model); err != nil {
			return fmt.Errorf("%s%w", prefix, err)
		}
		if e.Effort != "" && !slices.Contains(ClaudeEfforts(), e.Effort) {
			return fmt.Errorf("%seffort %q must be empty or one of %s", prefix, e.Effort, strings.Join(ClaudeEfforts(), ", "))
		}
	default:
		return fmt.Errorf("%sunsupported runtime", prefix)
	}
	return nil
}

// ValidateAssignment checks a whole assignment against a product set's roles. An entry equal to one of before,
// a choice already made, is carried as it is. A1b: every role of the set exactly once. (checked)
func ValidateAssignment(entries []Entry, roles []Key, before ...Entry) error {
	allowed := make(map[Key]bool, len(roles))
	for _, key := range roles {
		if key.Product == "" {
			return fmt.Errorf("product %q, role %q: the product key is empty", key.Product, key.Role)
		}
		if allowed[key] {
			return fmt.Errorf("product %q, role %q: the product set names this key twice", key.Product, key.Role)
		}
		allowed[key] = true
	}
	seen := make(map[Key]bool, len(entries))
	for _, entry := range entries {
		if !slices.Contains(before, entry) {
			if err := ValidateEntry(entry); err != nil {
				return err
			}
		}
		key := Key{Product: entry.Product, Role: entry.Role}
		if seen[key] {
			return fmt.Errorf("product %q, role %q: more than one entry", key.Product, key.Role)
		}
		if !allowed[key] {
			return fmt.Errorf("product %q, role %q: not a role of the product set", key.Product, key.Role)
		}
		seen[key] = true
	}
	for _, key := range roles {
		if !seen[key] {
			return fmt.Errorf("product %q, role %q: no entry", key.Product, key.Role)
		}
	}
	return nil
}

// EveryKey is e for every key of keys: what runs while no revision is stored.
func EveryKey(e Entry, keys []Key) []Entry {
	out := make([]Entry, len(keys))
	for i, k := range keys {
		out[i] = Entry{Runtime: e.Runtime, Product: k.Product, Role: k.Role, Model: e.Model, Effort: e.Effort}
	}
	return out
}

// Digest is the content digest of an assignment: "sha256:" and the hex sha256 of its canonical JSON.
// A1c: the canonical sorted JSON. (checked)
func Digest(entries []Entry) string {
	sorted := append([]Entry(nil), entries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Product != sorted[j].Product {
			return sorted[i].Product < sorted[j].Product
		}
		return sorted[i].Role < sorted[j].Role
	})
	canonical := make([]map[string]string, len(sorted))
	for i, entry := range sorted {
		canonical[i] = map[string]string{"effort": entry.Effort, "model": entry.Model, "product": entry.Product, "role": entry.Role, "runtime": entry.Runtime}
	}
	canonicalJSON, _ := json.Marshal(canonical)
	sum := sha256.Sum256(canonicalJSON)
	return "sha256:" + hex.EncodeToString(sum[:])
}
