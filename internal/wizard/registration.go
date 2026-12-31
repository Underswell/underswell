package wizard

import (
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/did"
	"underswell/internal/projectname"
)

// maxFolder is the longest folder path a registration request carries.
const maxFolder = 4096

// register records a signed-in person's registration request; the host installer applies it. The server reads and
// writes nothing of the folder.
func (s *server) register(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	if s.refusePageOnly(w, noInstallerProject) {
		authweb.Ended(w, did.Result{Outcome: did.Refused})
		return
	}
	if !p.Person() {
		refused(w, http.StatusForbidden, "not_a_person", "only a signed-in person registers the project")
		return
	}
	body, ok := readStrings(r, "name", "folder")
	if !ok {
		refused(w, http.StatusBadRequest, "bad_body", "the body must be {name, folder}")
		return
	}
	name, folder := body["name"], body["folder"]
	if name != "" && projectname.Check(name) != nil {
		refused(w, http.StatusUnprocessableEntity, "name_refused", "the project name is not accepted")
		return
	}
	if !plainFolder(folder) {
		refused(w, http.StatusUnprocessableEntity, "folder_refused", "the folder must be a clean absolute path")
		return
	}
	request, pending, err := s.state.Submit(name, folder)
	thing := did.Thing{Kind: did.ProjectThing, Name: name}
	switch {
	case err != nil:
		s.internal(w, err)
	case pending:
		outcome := did.Refused
		if request.Name == name && request.Folder == folder {
			outcome = did.Already
		}
		authweb.Ended(w, did.Result{Outcome: outcome, Thing: thing})
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a registration is already pending", "code": "registration_pending", "id": request.ID})
	default:
		authweb.Ended(w, did.Result{Outcome: did.Accepted, Thing: thing})
		writeJSON(w, http.StatusAccepted, map[string]string{"id": request.ID, "registration": "pending"})
	}
}

// refused answers a refusal found before anything is recorded, and says it.
func refused(w http.ResponseWriter, status int, code, text string) {
	authweb.Ended(w, did.Result{Outcome: did.Refused})
	refuse(w, status, code, text)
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
