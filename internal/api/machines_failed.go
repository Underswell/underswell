package api

import (
	"errors"
	"net/http"

	"underswell/internal/machines"
)

// machineFailed answers what Machines refused or could not do, with the fixed sentences of the machines.
func (h *machineHandler) machineFailed(w http.ResponseWriter, what string, err error) {
	for _, c := range []struct {
		is   error
		code int
	}{
		{machines.ErrInput, http.StatusBadRequest},
		{machines.ErrUnknown, http.StatusNotFound},
		{machines.ErrName, http.StatusConflict},
		{machines.ErrLogin, http.StatusConflict},
		{machines.ErrFingerprint, http.StatusConflict},
		{machines.ErrNoVolume, http.StatusConflict},
		{machines.ErrNoAnswer, http.StatusBadGateway},
		{machines.ErrHelper, http.StatusInternalServerError},
	} {
		if errors.Is(err, c.is) {
			refuse(w, c.code, c.is.Error())
			return
		}
	}
	h.internal(w, what, err)
}

// there refuses a change on a server without machines.
func (h *machineHandler) there(w http.ResponseWriter) bool {
	if h.machines == nil {
		refuse(w, http.StatusConflict, machines.ErrNoVolume.Error())
	}
	return h.machines != nil
}
