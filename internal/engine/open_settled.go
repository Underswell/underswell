package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"underswell/internal/streamwatch"
)

// setupLimit is the time of the setup's and of the end's reading, their own: the turn's may be over.
const setupLimit = 30 * time.Second

// turnClose is what is known of a turn once it has ended.
type turnClose struct {
	refused string // why it does not count, "" when it does, also when it ended badly
	unread  error  // why its end could not be checked
	unrun   bool   // it was interrupted while its setup ran: the model did not start
}

// refusal is the one judgement of a turn whose CLI was started, made before anything ends the turn. The stream
// was judged as it was read (open_whole.go); what is left is the setup's record, taken live or else from the log.
func (e *Engine) refusal(ctx context.Context, a *attempt, live *SetupRecord, interrupted bool) (s turnClose) {
	s.unread = a.unchecked
	if v := a.verdict.Violation; v != nil && !cutTurn(v) {
		s.refused = broke(v)
		return s
	}
	if a.unchecked != nil { // the watch did not read it all: the whole record is judged before the work is kept
		if v := e.judgeWhole(ctx, a); v != nil {
			s.refused = broke(v)
			return s
		}
	}
	if live != nil && live.Problem == "" || a.runtime().Setup(func() string { return "" }) == nil { // Claude records none
		return s
	}
	own, cancel := context.WithTimeout(context.WithoutCancel(ctx), setupLimit)
	defer cancel()
	logs, err := e.cfg.Docker.Run(own, nil, "logs", IdentityName(a.id))
	if err != nil { // no refusal is made from a reading that is missing
		if live != nil { // but what was read live and found bad stands
			s.refused = "setup: " + live.Problem
			return s
		}
		s.unread = fmt.Errorf("the setup's record was not read: %w", err)
		return s
	}
	rec := setupOf(a.runtime(), a.sel.model, func() string { return logs.Stderr })
	ran := setupEnded(a.runtime().Name(), logs.Stderr)
	switch {
	case rec.Problem == "":
	case !ran && interrupted && a.verdict.Events == 0 && logs.Stdout == "":
		s.unrun = true
	case !ran:
		s.refused = "setup: the identity's log holds no record of the setup: " + rec.Problem
	default:
		s.refused = "setup: " + rec.Problem
	}
	return s
}

// judgeWhole judges the record of a turn whose stream was not read to its end, as followTurn judges the stream. nil:
// no rule was broken in it, or it could not be read, which the turn's end then tells.
func (e *Engine) judgeWhole(ctx context.Context, a *attempt) *streamwatch.Violation {
	own, cancel := context.WithTimeout(context.WithoutCancel(ctx), setupLimit)
	defer cancel()
	logs, err := e.cfg.Docker.Run(own, nil, "logs", IdentityName(a.id))
	if err != nil {
		return nil
	}
	lines := &wholeLines{r: strings.NewReader(logs.Stdout), drop: func() bool { return true }, ended: func() error { return nil }}
	stream := streamwatch.Settled{Reader: lines, Past: func(v streamwatch.Violation) bool { return cutTurn(&v) }}
	v, _ := a.runtime().Watch(stream, a.sel.model, func(streamwatch.Violation) {})
	if w := v.Violation; w != nil && (w.Reason == "event-before-start" || w.Reason == "event-before-init") {
		return nil // the record's beginning is gone (rotation): it is not the whole record, and it judges nothing
	}
	return v.Violation
}
