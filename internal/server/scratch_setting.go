package server

import (
	"sync/atomic"

	"underswell/internal/sandbox"
)

// ScratchSetting is the /tmp size of a tool container in force: the current revision kept in memory, since there is one
// process. The start rule sets it, a stored revision of the API replaces it after the commit, and the engine's settings
// port reads it when a tool container starts. Unset, it is the default of 8 GiB.
type ScratchSetting struct{ bytes atomic.Int64 }

// Bytes is the /tmp size of a tool container started now.
func (s *ScratchSetting) Bytes() int64 {
	if b := s.bytes.Load(); b != 0 {
		return b
	}
	return sandbox.DefaultScratchBytes
}

// Replace sets the value in force; on a nil setting it does nothing.
func (s *ScratchSetting) Replace(bytes int64) {
	if s != nil {
		s.bytes.Store(bytes)
	}
}
