package engine

import (
	"errors"
	"io"

	"underswell/internal/bridgetools"
	"underswell/internal/models"
	"underswell/internal/sandbox"
	"underswell/internal/streamwatch"
)

// Runtime is the agent CLI that an engine process runs (one runtime per engine process). It holds exactly
// what differs between the CLIs: the identity container's launch and its image, the proxy image whose
// allowlist fits the vendor, the session volume, the model defaults and catalog, and the watch of the CLI's
// event stream. Everything else of the topology is the engine's and is the same for every runtime.
type Runtime interface {
	// Name is the runtime as the model assignment's entries name it: "claude" or "codex".
	Name() string
	// IdentityImage and ProxyImage are the default images; the binary's flags may name others.
	IdentityImage() string
	ProxyImage() string
	// SessionVolume is the signed-in CLI session that only the identity container mounts.
	SessionVolume() string
	// Models is the runtime's ordered defaults (its ladder); the first one is the default.
	Models() []string
	// ValidateModel accepts a name of the runtime's form.
	ValidateModel(id string) error
	IdentityRunArgs(s IdentitySpec, check sandbox.MountChecker) ([]string, error)
	// Watch reads the CLI's event stream to its end and calls kill once, at the first
	// violation. model is the run's model.
	Watch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error)
	// Setup is what the identity recorded before the CLI started, read once the run has ended:
	// the evidence to append before every other entry, or nil when the runtime records nothing.
	// stderr returns the identity's error output; a runtime that needs nothing never calls it.
	Setup(stderr func() string) *SetupRecord
}

// SetupRecord is one evidence entry of a runtime's setup. Problem says why the setup breaks a
// rule, which fails the attempt; it is "" when it does not.
type SetupRecord struct {
	Kind, Subject string
	Payload       any
	Problem       string
}

// RuntimeByName is the runtime of the binary's --runtime flag.
func RuntimeByName(name string) (Runtime, error) {
	switch name {
	case "claude":
		return ClaudeCode{}, nil
	case "codex":
		return Codex{}, nil
	case "opencode":
		return OpenCode{}, nil // The qualification install's --runtime
	case "copilot":
		return Copilot{}, nil
	}
	return nil, errors.New("the runtime must be claude, codex, opencode or copilot")
}

// ClaudeCode is the signed-in Claude Code CLI of step 1.
type ClaudeCode struct{}

func (ClaudeCode) Name() string                  { return "claude" }
func (ClaudeCode) IdentityImage() string         { return "uw-identity:step1" }
func (ClaudeCode) ProxyImage() string            { return "uw-proxy:step1" }
func (ClaudeCode) SessionVolume() string         { return sandbox.SessionVolume }
func (ClaudeCode) Models() []string              { return models.Allowed() }
func (ClaudeCode) ValidateModel(id string) error { return models.ValidateName("claude", id) }

func (ClaudeCode) IdentityRunArgs(s IdentitySpec, check sandbox.MountChecker) ([]string, error) {
	return IdentityRunArgs(s, check)
}

// Watch checks every reported model against the approved catalog, against the first one reported and
// against model, the selection's: the init event and each modelUsage key must name it.
func (ClaudeCode) Watch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return streamwatch.WatchModel(r, bridgetools.ExpectedInitTools(), model, kill)
}

// Setup: Claude's init event carries its tools and MCP servers, which the watch records.
func (ClaudeCode) Setup(func() string) *SetupRecord { return nil }
