package console

import (
	"net/http"
	"regexp"

	"underswell/internal/authweb"
	"underswell/internal/did"
)

// say tells the guard how the work of this request ended and on what (users design v3, section 6, rule 3), as the
// JSON routes do: a handler of a POST says Refused before it does anything, then what the part that did the work
// answered; the last word stands. No id names no thing.
func say(w http.ResponseWriter, o did.Outcome, kind, id string, precise ...did.Act) {
	r := did.Result{Outcome: o}
	if id != "" {
		r.Thing = did.Thing{Kind: kind, ID: id}
	}
	for _, act := range precise {
		r.Did = act
	}
	authweb.Ended(w, r)
}

// uuidOnly is id when it has the form of an id of ours, else "": what a form carried is not stored as sent.
func uuidOnly(id string) string {
	if uuidForm.MatchString(id) {
		return id
	}
	return ""
}

var uuidForm = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
