package codexrun

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"underswell/internal/bridgetools"
	"underswell/internal/models"
	"underswell/internal/streamwatch"
)

// Watch is the engine's watch of a codex exec --json stream while the attempt runs (the B2
// criterion, measured on the pinned 0.167.0). It reads every line and calls kill once, at the first
// one that breaks a rule, with that exact line; nothing after it is read. What fails the attempt:
//
//	unparseable-event   a line that is not a JSON object with a string "type" (fails closed)
//	event-too-large     an event over streamwatch.MaxEvent
//	event-before-start  an event before thread.started
//	unknown-event       an event type that 0.167.0 was not measured to print
//	model-rerouted      a reroute or fallback in the CLI's own error report (not tool-call data)
//	model-off-ladder    a reported model off the Codex ladder
//	model-changed       a reported ladder model other than the run's
//	stream-error        an "error" event (a reconnection included)
//	turn-failed         a turn.failed event
//	turn-order          a turn that starts inside a turn, or ends without starting
//	item-not-allowed    an item other than text, a bridge tool on the bridge, or one of the four
//	                    approved inert tools with its exact measured event (JudgeItems)
//
// The stream names no model on a normal turn, so the verdict reports none: the run's model is
// the one the vector asked for, and every turn is checked against it. Started is thread.started;
// Result is the last turn.completed, with its usage, unless another turn is still open.
func Watch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return watch(r, model, kill, bridgetools.Names())
}

// OpenWatch is Watch for an open attempt: a bridge call may be any tool of the open list.
func OpenWatch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return watch(r, model, kill, bridgetools.NamesFor(true))
}

func watch(r io.Reader, model string, kill func(streamwatch.Violation), names []string) (streamwatch.Verdict, error) {
	// A run may ask for any model of the approved catalog.
	if err := models.ValidateName("codex", model); err != nil {
		return streamwatch.Verdict{}, err
	}
	w := &watcher{model: model, names: names}
	br := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := streamwatch.ReadEvent(br)
		line = bytes.TrimSpace(line)
		var viol *streamwatch.Violation
		switch {
		case len(line) > 0:
			w.v.Events++
			viol = w.event(line)
		case errors.Is(err, streamwatch.ErrTooLarge):
			w.v.Events++
			viol = &streamwatch.Violation{Reason: "event-too-large", Detail: fmt.Sprintf("an event is over %d bytes", streamwatch.MaxEvent),
				Event: json.RawMessage(`"(over the cap)"`)}
		}
		if viol != nil && streamwatch.Stops(r, *viol) {
			w.v.Violation = viol
			kill(*viol)
			return w.v, nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return w.v, nil
			}
			return w.v, err
		}
	}
}

type watcher struct {
	model string
	v     streamwatch.Verdict
	turns int
	open  bool
	items Items
	names []string // the bridge's tools of this run
}

func violation(reason string, line []byte, format string, a ...any) *streamwatch.Violation {
	return &streamwatch.Violation{Reason: reason, Detail: fmt.Sprintf(format, a...), Event: json.RawMessage(bytes.Clone(line))}
}

// event judges one line.
func (w *watcher) event(line []byte) *streamwatch.Violation {
	var ev map[string]any
	if err := json.Unmarshal(line, &ev); err != nil || ev == nil {
		return violation("unparseable-event", line, "the line is not a JSON object")
	}
	typ, ok := ev["type"].(string)
	if !ok {
		return violation("unparseable-event", line, "the event has no string \"type\"")
	}
	if !w.v.Started && typ != "thread.started" {
		return violation("event-before-start", line, "a %s event came before thread.started", typ)
	}
	if reason, why := otherModel(string(line), ev, w.model); reason != "" {
		return violation(reason, line, "the run is on %s and %s", w.model, why)
	}
	switch {
	case typ == "thread.started":
		w.v.Started = true
	case typ == "turn.started":
		if w.open {
			return violation("turn-order", line, "turn %d starts before turn %d ends", w.turns+1, w.turns)
		}
		w.turns, w.open = w.turns+1, true
		w.v.Result = nil
	case typ == "turn.completed":
		return w.turnCompleted(ev, line)
	case typ == "turn.failed":
		w.open = false
		errObj, _ := ev["error"].(map[string]any)
		return violation("turn-failed", line, "turn %d failed: %s", w.turns, errorMessage(errObj))
	case typ == "error":
		return violation("stream-error", line, "the CLI reported an error on the stream: %s", errorMessage(ev))
	case typ == "item.started" || typ == "item.updated" || typ == "item.completed":
		item, _ := ev["item"].(map[string]any)
		if err := judgeItem(item, typ == "item.completed", &w.items, w.names); err != nil {
			return violation("item-not-allowed", line, "%v", err)
		}
	default:
		return violation("unknown-event", line, "the event type %q was not measured on %s", typ, PinnedVersion)
	}
	return nil
}

// errorMessage is the CLI's own words of an error, cut to 300 bytes: they go into the attempt's
// reason, where an expired session must be recognizable.
func errorMessage(m map[string]any) string {
	s, _ := m["message"].(string)
	return truncate(s)
}

func (w *watcher) turnCompleted(ev map[string]any, line []byte) *streamwatch.Violation {
	if !w.open {
		return violation("turn-order", line, "a turn ends that never started")
	}
	w.open = false
	res := &streamwatch.Result{Subtype: "turn.completed", NumTurns: w.turns}
	if usage, ok := ev["usage"]; ok {
		res.Usage, _ = json.Marshal(usage)
	}
	w.v.Result = res
	return nil
}
