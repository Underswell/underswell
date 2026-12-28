package api

import "net/http"

// conflict answers a 409 refusal of a create, a land or a decision with its fixed text and its stable code (console v2
// S1e): a client tells the cases apart by "code", never by "error", whose text stays as it was.
func conflict(w http.ResponseWriter, code, reason string) {
	writeJSON(w, http.StatusConflict, map[string]string{"error": reason, "code": code})
}
