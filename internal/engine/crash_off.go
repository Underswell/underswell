//go:build !e2e

package engine

// crashAt is the crash hook of the e2e build. The production build has none: this empty function is
// all it carries (internal/guards checks the binary's symbols).
func (e *Engine) crashAt(string, int) {}
