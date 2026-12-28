package engine

import (
	"underswell/internal/prep"
	"underswell/internal/sandbox"
)

// into gives a sandbox request the attempt's own image and its read-only mounts: the composed image and, from the tools
// volume and the cache volume of its preparation, what the ecosystem's tools read. The engine alone sets them; a nil
// environment (a fixed-image attempt) changes nothing.
func (e *DynEnv) into(r sandbox.Request) sandbox.Request {
	if e == nil {
		return r
	}
	r.Image = e.Image
	r.Deps = prep.DepMounts(e.Ecosystem, e.Tool, e.ToolDir, e.Volume)
	return r
}
