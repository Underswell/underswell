package server

import (
	"log/slog"

	"underswell/internal/webui"
)

// consoleBundle is the external console bundle the options name, read and verified at the start, or nil: none named,
// or one refused, which log notes in one line. With nil, /app/ serves the embedded console, which links console v1.
func consoleBundle(o Options, log *slog.Logger) *webui.Bundle {
	if o.ConsoleBundleDir == "" {
		return nil
	}
	b, err := webui.Load(o.ConsoleBundleDir, o.ConsoleBundleDigest)
	if err != nil {
		log.Warn("console bundle refused, /app/ serves the embedded console", "err", err)
		return nil
	}
	log.Info("console bundle in use at /app/", "build", b.Build())
	return b
}
