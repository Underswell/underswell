package api

import (
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/newer"
)

// newVersion is what the last look found; a variable, so that a check can replace it.
var newVersion = newer.Current

// GET /api/newer: the newer public release, or null; from memory.
func (h *handler) newer(w http.ResponseWriter, _ *http.Request, _ auth.Principal) {
	writeJSON(w, http.StatusOK, newVersion())
}
