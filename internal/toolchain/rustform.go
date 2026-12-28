package toolchain

import (
	"regexp"
	"strings"
)

// rustWord finds channel or rust-version as a whole word, such as the key of an inline table, in the text.
var rustWord = regexp.MustCompile("(^|[^A-Za-z0-9_-])(channel|rust-version)($|[^A-Za-z0-9_-])")

// rustHas says whether one part of the key is s.
func rustHas(parts []string, s string) bool {
	for _, p := range parts {
		if p == s {
			return true
		}
	}
	return false
}

// rustMentions says whether the text names the key want as a whole word.
func rustMentions(text, want string) bool {
	for _, m := range rustWord.FindAllStringSubmatch(text, -1) {
		if m[2] == want {
			return true
		}
	}
	return false
}

// rustInherits says whether the key and value take the rust-version from the workspace: rust-version = { workspace = true }
// or rust-version.workspace = true. Such a line declares nothing here (the workspace declares it where it is written).
func rustInherits(parts []string, value, want string) bool {
	if want != "rust-version" {
		return false
	}
	n := len(parts)
	if parts[n-1] == want {
		if !strings.HasPrefix(value, "{") {
			return false
		}
		pairs, ok := rustInline(value)
		return ok && len(pairs) == 1 && len(pairs[0].key) == 1 && pairs[0].key[0] == "workspace" && !pairs[0].str && pairs[0].val == "true"
	}
	if i := strings.Index(value, "#"); i >= 0 {
		value = value[:i]
	}
	return n >= 2 && parts[n-2] == want && parts[n-1] == "workspace" && strings.Trim(value, rustBlank) == "true"
}
