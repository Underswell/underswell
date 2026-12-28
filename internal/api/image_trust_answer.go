package api

import (
	"errors"
	"net/http"

	"underswell/internal/imagetrust"
)

// answer writes the stored setting, or the refusal its error maps to; any other error is internal (logged, not shown).
func (h *trustHandler) answer(w http.ResponseWriter, what string, got imagetrust.Setting, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, trustView(got))
	case errors.Is(err, imagetrust.ErrMoved):
		refuse(w, http.StatusConflict, imagetrust.ErrMoved.Error())
	case errors.Is(err, imagetrust.ErrHost):
		refuse(w, http.StatusConflict, imagetrust.ErrHost.Error())
	case errors.Is(err, imagetrust.ErrNoSetting):
		refuse(w, http.StatusNotFound, imagetrust.ErrNoSetting.Error())
	case errors.Is(err, imagetrust.ErrRefused):
		refuse(w, http.StatusUnprocessableEntity, imagetrust.ErrRefused.Error())
	default:
		h.internal(w, what, err)
	}
}
