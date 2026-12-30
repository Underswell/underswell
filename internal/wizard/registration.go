package wizard

import (
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"underswell/internal/auth"
	"underswell/internal/projectname"
)

// maxFolder is the longest folder path a registration request carries.
const maxFolder = 4096

// register records the first account's registration request; the host installer applies it. The server reads and
// writes nothing of the folder.
func (s *server) register(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	if s.refusePageOnly(w, noInstallerProject) {
		return
	}
	if !p.First {
		refuse(w, http.StatusForbidden, "not_first_account", "only the first account registers the project")
		return
	}
	body, ok := readStrings(r, "name", "folder")
	if !ok {
		refuse(w, http.StatusBadRequest, "bad_body", "the body must be {name, folder}")
		return
	}
	name, folder := body["name"], body["folder"]
	if name != "" && projectname.Check(name) != nil {
		refuse(w, http.StatusUnprocessableEntity, "name_refused", "the project name is not accepted")
		return
	}
	if !plainFolder(folder) {
		refuse(w, http.StatusUnprocessableEntity, "folder_refused", "the folder must be a clean absolute path")
		return
	}
	request, pending, err := s.state.Submit(name, folder)
	switch {
	case err != nil:
		s.internal(w, err)
	case pending:
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a registration is already pending", "code": "registration_pending", "id": request.ID})
	default:
		writeJSON(w, http.StatusAccepted, map[string]string{"id": request.ID, "registration": "pending"})
	}
}

// plainFolder is an absolute clean path of at most maxFolder bytes, valid UTF-8, without NUL or a line end.
func plainFolder(folder string) bool {
	return len(folder) <= maxFolder && utf8.ValidString(folder) && !strings.ContainsAny(folder, string([]rune{0, 10, 13})) &&
		filepath.IsAbs(folder) && filepath.Clean(folder) == folder
}

// registration is the installer's read of the pending request: 200 with it, or 204 with no body.
func (s *server) registration(w http.ResponseWriter, _ *http.Request, _ auth.Principal) {
	request, ok := s.state.Pending()
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": request.ID, "name": request.Name, "folder": request.Folder})
}
