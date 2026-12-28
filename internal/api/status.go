package api

import (
	"net/http"
	"runtime"
	"runtime/debug"

	"underswell/internal/auth"
	"underswell/internal/storage"
	"underswell/internal/webui"
)

// embeddedVersion reads the embedded migration version for the status route.
// Row 128 (docs/findings/mvp-recorded-limits-2.md): a variable, so that its 500 path can be reached.
var embeddedVersion = storage.EmbeddedVersion

// Console v2 slice 1: GET /api/status reports this binary's state. (checked)
func (h *handler) status(w http.ResponseWriter, _ *http.Request, _ auth.Principal) {
	version, err := embeddedVersion()
	if err != nil {
		h.internal(w, "read embedded migration version", err)
		return
	}
	revision := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				revision = s.Value
			}
		}
	}
	// Console v2 S1f: the embedded console build and the engine's slots.
	writeJSON(w, http.StatusOK, map[string]any{"embedded_migration_version": version,
		"go_version": runtime.Version(), "vcs_revision": revision, "web_build": webui.Build(), "slots": h.inst.slots()})
}
