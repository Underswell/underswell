package server

import (
	"underswell/internal/api"
	"underswell/internal/engine"
)

// modelDefault is what the console shows for a job with no stored entry: the unit's first runtime
// and its --model flag; nil when no model is named.
func modelDefault(runtimes []string, model string) *api.ModelDefault {
	if model == "" {
		return nil
	}
	return &api.ModelDefault{Runtime: runtimes[0], Model: model, Effort: engine.UnitEffort(runtimes[0], model)}
}
