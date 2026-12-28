package server

import (
	"errors"
	"strconv"

	"underswell/internal/engine"
	"underswell/internal/prep"
)

func (h *depsHost) ports() engine.DepsLockPorts {
	return engine.DepsLockPorts{Check: h.check, Regenerate: h.regenerate, Stop: h.stop, Start: h.start, Commit: h.commit, Release: h.release}
}

// check judges the agent's change of its manifest: prep's refusal becomes the engine's, named by the code and by the dependency at fault.
func (h *depsHost) check(before, after engine.DepsFiles) error {
	_, err := prep.CheckDepsChange(prep.DepsFiles(before), prep.DepsFiles(after))
	var r *prep.DepsRefusal
	if !errors.As(err, &r) {
		return err
	}
	why := r.Why
	if r.Name != "" {
		why = strconv.Quote(short(r.Name)) + ": " + why
	}
	return &engine.DepsRefusal{Code: r.Code, Why: why}
}
