package server

import "underswell/internal/sandbox"

// startLimits are the limits Run configures: the options' own, or today's when they hold none.
func (o Options) startLimits() sandbox.Limits {
	if o.Limits == (sandbox.Limits{}) {
		return sandbox.DefaultLimits()
	}
	return o.Limits
}
