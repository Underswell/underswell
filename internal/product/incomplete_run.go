package product

import (
	"context"
	"errors"
)

// ErrIncompleteRun marks a tool's Result error for a run whose stream was cut before the run ended
// although its command exited 0: a stopped exec client, not a result. The verifier writes no
// verdict on it, the attempt's snapshot stays, and the recovery at the next start judges the
// attempt again.
var ErrIncompleteRun = errors.New("incomplete run: the stream was cut before the run ended")

// finalRerun is the context key of FinalRerun.
type finalRerun struct{}

// FinalRerun is ctx for a verification that nobody judges again: the start's recovery. A re-run cut
// there is a final "error" verdict, not "no verdict", so a stream that is cut every time (a broken
// or a tampered run) cannot hold the engine's start for ever.
func FinalRerun(ctx context.Context) context.Context {
	return context.WithValue(ctx, finalRerun{}, true)
}

// IsFinalRerun reports whether ctx is FinalRerun's.
func IsFinalRerun(ctx context.Context) bool {
	final, _ := ctx.Value(finalRerun{}).(bool)
	return final
}
