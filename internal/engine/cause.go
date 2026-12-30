package engine

import (
	"context"
	"errors"
)

// Why a stopped attempt ended (Bosun). A cause can earn one more paid try, so each is given only for what the engine
// saw itself; empty is not known. The words are migration 025's.
const (
	causeRestart = "restart" // the server's own end stopped it, or the recovery at start closed it
	causeTimeout = "timeout" // the engine's own time limit killed it
)

// setUpFailed records a set-up step that failed. The server's end while an attempt is set up is a stop of the server,
// not a fault of the step.
func (a *attempt) setUpFailed(ctx context.Context, step string, err error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		a.ctxEnd = ctx.Err()
	}
	a.problem("%s: %v", step, err)
}

// cause says why the run was stopped; the first case that holds wins. An engine problem, a successful result (whatever
// the exit code) and a reported turn limit leave nothing to pay again for.
func (a *attempt) cause() string {
	r := a.verdict.Result
	switch {
	case !a.timedOut && errors.Is(a.ctxEnd, context.Canceled): // setUpFailed
		return causeRestart
	case a.errored || (r != nil && (!r.IsError || r.Subtype == "error_max_turns")):
		return ""
	case a.timedOut && errors.Is(a.ctxEnd, context.Canceled):
		return causeRestart
	case a.timedOut && a.ctxEnd == nil:
		return causeTimeout
	case !a.timedOut && a.providerUnreached():
		return causeNetwork // cause_network.go
	}
	return ""
}
