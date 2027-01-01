package engine

import (
	"context"
	"fmt"

	"underswell/internal/streamwatch"
)

// followTurn reads a turn's stream through the watch, once. A cut (the time, a stop) or the provider's error
// stops the CLI alone, and the same watch reads on to the stream's end; a broken rule found there wins.
func (e *Engine) followTurn(ctx context.Context, a *attempt) error {
	runCtx, cancel := context.WithTimeout(ctx, e.runTimeout(a))
	defer cancel()
	own, end := context.WithCancel(context.WithoutCancel(ctx))
	defer end()
	name := IdentityName(a.id)
	rd, err := e.cfg.Streamer.Follow(own, name)
	if err != nil {
		e.kill(ctx, a, "the stream was not followed")
		a.unchecked = err
		return err
	}
	defer rd.Close()

	s := &stopper{e: e, own: own, name: name, rd: rd}
	unwatch := context.AfterFunc(runCtx, s.stop)

	var first *streamwatch.Violation // the provider's own error
	lines := &wholeLines{r: rd, drop: s.cut.Load, ended: func() error { return endOf(rd) }}
	stream := streamwatch.Settled{Reader: lines, Past: func(v streamwatch.Violation) bool {
		if !cutTurn(&v) {
			return false
		}
		if first == nil {
			first = &v
			s.stop()
		}
		return true
	}}
	v, err := a.runtime().Watch(stream, a.sel.model, func(streamwatch.Violation) { e.kill(ctx, a, "the event watch fired") })
	unwatch()
	unchecked := s.after()
	hard := v.Violation != nil
	if !hard {
		v.Violation = first
	}
	a.verdict = v
	if hard {
		return nil
	}
	cut := s.cut.Load()
	a.killed = a.killed || cut
	if !cut && err != nil {
		e.kill(ctx, a, "the stream could not be read")
		unchecked = err
	}
	if lines.lost != nil && unchecked == nil {
		if !cut {
			e.kill(ctx, a, "the follower ended before the stream did")
		}
		unchecked = fmt.Errorf("the stream was not followed to its end: %w", lines.lost)
	}
	a.unchecked = unchecked
	if first == nil && runCtx.Err() != nil {
		a.timedOut = true
		a.ctxEnd = ctx.Err()
		return nil
	}
	if cut {
		return nil
	}
	return err
}
