package models

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The form of a name kept in the list. It stands beside the closed lists: until a caller moves to it, no new name
// is stored or run.

// The name's alphabet; 64 characters in all, the OpenCode prefix counted.
var nameForm = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*$`)

const (
	openCodePrefix = "opencode/"
	copilotPrefix  = "copilot/"
)

// Words that are an alias or a routing choice, never one model's full name.
var reservedNames = []string{"auto", "default", "latest", "opus", "sonnet", "haiku", "fable", "best", "codex-auto-review"}

// ValidateName checks the form of a name for one provider.
func ValidateName(runtime, name string) error {
	refused := func(why string) error { return fmt.Errorf("runtime %q: model name %q %s", runtime, name, why) }
	if len(name) > 64 {
		return refused("is over 64 characters")
	}
	part := name
	switch runtime {
	case "opencode":
		var ok bool
		if part, ok = strings.CutPrefix(name, openCodePrefix); !ok {
			return refused("must be " + openCodePrefix + "<name>")
		}
	case "copilot":
		var ok bool
		if part, ok = strings.CutPrefix(name, copilotPrefix); !ok {
			return refused("must be " + copilotPrefix + "<name>")
		}
		if name == copilotAuto { // the one choice by routing that is a name, and only Copilot's
			return nil
		}
	case "claude", "codex":
	default:
		return refused("has an unsupported runtime")
	}
	low := strings.ToLower(part)
	if slices.Contains(reservedNames, low) || strings.HasSuffix(low, "-latest") {
		return refused("is a reserved word, not a full name")
	}
	if !nameForm.MatchString(part) {
		return refused("must start with a letter or digit and hold only a-z, 0-9, dot and dash")
	}
	// A name belongs to one provider: ours are taken (the list's table keeps the person's ones).
	if owner := readyRuntime(name); owner != "" && owner != runtime {
		return refused("belongs to " + owner)
	}
	return nil
}

func readyRuntime(name string) string {
	switch {
	case Validate(name) == nil:
		return "claude"
	case ValidateCodexProduct(name) == nil:
		return "codex"
	}
	return ""
}
