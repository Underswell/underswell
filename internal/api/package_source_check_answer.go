package api

import (
	"errors"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/pkgsource"
)

// refused answers an error of the check with its status and a fixed text: what the error wraps never reaches the caller.
func (h *checkHandler) refused(w http.ResponseWriter, id string, err error) {
	switch {
	case errors.Is(err, pkgsource.ErrNoSource):
		refuse(w, http.StatusNotFound, pkgsource.ErrNoSource.Error())
	case errors.Is(err, pkgsource.ErrSourceID):
		refuse(w, http.StatusUnprocessableEntity, pkgsource.ErrSourceID.Error())
	case errors.Is(err, pkgsource.ErrFileBehind):
		refuse(w, http.StatusConflict, "the credential file does not match the source's record: set the credential again")
	case errors.Is(err, pkgsource.ErrCheckDisabled):
		refuse(w, http.StatusConflict, "the source is disabled: enable it before a check")
	case errors.Is(err, pkgsource.ErrCheckBusy):
		refuse(w, http.StatusTooManyRequests, pkgsource.ErrCheckBusy.Error())
	case errors.Is(err, pkgsource.ErrProbeFailed):
		h.log.Error("a package source probe could not run", "source", id)
		tell(w, did.Unknown, "", "")
		refuse(w, http.StatusBadGateway, pkgsource.ErrProbeFailed.Error())
	default: // the error is not logged: a port may word it with a value; the source id finds the cause
		h.log.Error("a package source check failed", "source", id)
		tell(w, did.Unknown, "", "")
		refuse(w, http.StatusInternalServerError, "the check failed")
	}
}
