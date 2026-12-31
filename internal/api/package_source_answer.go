package api

import (
	"errors"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/auth"
	"underswell/internal/pkgsource"
)

// actorOf is the change's author: a person through her browser session.
func actorOf(p auth.Principal) pkgsource.Actor {
	return pkgsource.Actor{AccountID: p.AccountID, Via: "session"}
}

// checked answers a definition's refusal, which names its field only; true when there is none.
func (h *sourcesHandler) checked(w http.ResponseWriter, err error) bool {
	if err != nil {
		refuse(w, http.StatusUnprocessableEntity, err.Error())
	}
	return err == nil
}

// answer writes the stored source, or the refusal its error maps to; any other error is internal (logged, not shown).
func (h *sourcesHandler) answer(w http.ResponseWriter, what string, status int, got pkgsource.Stored, err error) {
	if errors.Is(err, pkgsource.ErrStaleStage) { // a refused change left its staged file: logged whatever the refusal below is
		h.log.Error("a refused package source change left its staged credential file", "what", what, "error", err.Error())
	}
	switch {
	case err == nil:
		tellThing(w, did.Done, did.Thing{Kind: did.SourceThing, ID: got.ID, Name: got.Name})
		writeJSON(w, status, sourceView(got))
	case errors.Is(err, pkgsource.ErrMoved):
		refuse(w, http.StatusConflict, pkgsource.ErrMoved.Error())
	case errors.Is(err, pkgsource.ErrName):
		refuse(w, http.StatusConflict, pkgsource.ErrName.Error())
	case errors.Is(err, pkgsource.ErrNoSource):
		refuse(w, http.StatusNotFound, pkgsource.ErrNoSource.Error())
	case errors.Is(err, pkgsource.ErrRefused):
		refuse(w, http.StatusUnprocessableEntity, pkgsource.ErrRefused.Error())
	default:
		h.internal(w, what, err)
	}
}
