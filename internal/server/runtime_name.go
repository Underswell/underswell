package server

import "underswell/internal/engine"

// RuntimeName is the unit's runtime as the model assignment's entries name it: "claude" for
// engine.ClaudeCode, "codex" for engine.Codex, and "" for any other, which no entry names, so that
// the store and the start checks fail closed.
func (o Options) RuntimeName() string {
	switch o.Runtime.(type) {
	case engine.ClaudeCode:
		return "claude"
	case engine.Codex:
		return "codex"
	case engine.OpenCode:
		return "opencode"
	case engine.Copilot:
		return "copilot"
	}
	return ""
}

// RuntimeNames are the runtimes of this release as the entries name them: the unit's runtime, then the
// extra one when the flags configure it.
func (o Options) RuntimeNames() []string {
	names := []string{o.RuntimeName()}
	for _, x := range o.Extras() {
		names = append(names, x.Runtime.Name())
	}
	return names
}
