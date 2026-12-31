package api

import (
	"net/http"

	"underswell/internal/authweb"
	"underswell/internal/did"
)

// tellThing is tell for a thing that has a name of its own.
func tellThing(w http.ResponseWriter, o did.Outcome, t did.Thing) {
	authweb.Ended(w, did.Result{Outcome: o, Thing: t})
}

// tell says to the guard how the work of this request ended and on what (users design v3, section 6, rule 3); the
// last word stands. A handler of a POST says Refused before it does anything, so that every refusal found before a
// write says so, and then what the part that did the work answered: an internal failure there is Unknown, since the
// change may have been stored and only its answer lost. An id that is none names no thing.
func tell(w http.ResponseWriter, o did.Outcome, kind, id string, precise ...did.Act) {
	r := did.Result{Outcome: o}
	if uuid.MatchString(id) {
		r.Thing = did.Thing{Kind: kind, ID: id}
	}
	for _, act := range precise {
		r.Did = act
	}
	authweb.Ended(w, r)
}
