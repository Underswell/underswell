package engine

import (
	"context"
	"errors"
)

// depsLeaves collects the errors an error is made of: the joined and the wrapped, down to a refusal or an error that wraps nothing. An
// error whose wrapped errors are all nil is a leaf itself, so that it is never lost.
func depsLeaves(err error) []error {
	var out []error
	switch u := err.(type) {
	case nil:
		return nil
	case *DepsRefusal:
		return []error{u}
	case interface{ Unwrap() []error }:
		for _, c := range u.Unwrap() {
			out = append(out, depsLeaves(c)...)
		}
	case interface{ Unwrap() error }:
		out = depsLeaves(u.Unwrap())
	default:
		return []error{err}
	}
	if len(out) == 0 {
		return []error{err}
	}
	return out
}

// depsSplit says which refusal err holds (all of them, one after the other) and whether it holds anything else (an infrastructure failure).
func depsSplit(err error) (refusal *DepsRefusal, infra bool) {
	for _, l := range depsLeaves(err) {
		if r, ok := l.(*DepsRefusal); !ok {
			infra = true
		} else if refusal == nil {
			refusal = r
		} else {
			refusal = &DepsRefusal{refusal.Code, refusal.Why + "; " + r.Error()}
		}
	}
	return refusal, infra
}

// depsInfra is an infrastructure failure that holds an error for errors.Is and never unwraps: a refusal inside it is not one.
type depsInfra struct {
	msg string
	err error
}

func (e depsInfra) Error() string        { return e.msg }
func (e depsInfra) Is(target error) bool { return errors.Is(e.err, target) }

// depsAlive is err joined with the error of ctx: a cancelled run goes no further, whatever its last step answered, and is never a
// judgment, whatever it answered with.
func depsAlive(ctx context.Context, err error) error {
	cerr := ctx.Err()
	switch {
	case cerr == nil || errors.Is(err, cerr):
		return err
	case err == nil:
		return cerr
	}
	return errors.Join(err, cerr)
}
