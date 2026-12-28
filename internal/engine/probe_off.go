//go:build !e2e

package engine

import "context"

// probe is the isolation probe hook. The production build has no isolation probe: it writes the
// observation of a failed or errored attempt to the engine's process log only (terminal.go;
// internal/guards checks the symbols).
func (e *Engine) probe(ctx context.Context, a *attempt) { e.logTerminal(ctx, a) }

// buildKinds: the production build records no kind of its own.
var buildKinds []string

// terminalExtras: the production build writes no extra block.
func terminalExtras(string) []terminalExtra { return nil }
