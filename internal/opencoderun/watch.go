package opencoderun

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"underswell/internal/bridgetools"
	"underswell/internal/models"
	"underswell/internal/streamwatch"
)

// Watch is the engine's watch of an `opencode run --format json` stream while the attempt runs (phase B
// F4 and F6, measured on the pinned 1.19.6). It reads every line and calls kill once, at the first one
// that breaks a rule, with that exact line; nothing after it is read. What fails the attempt:
//
//	unparseable-event   a line that is not a JSON object with a string "type" (fails closed)
//	event-too-large     an event over streamwatch.MaxEvent
//	event-before-start  an event before the first step_start
//	unknown-event       a type outside the measured step_start, text, tool_use, step_finish and error
//	session-changed     an event without the run's one sessionID, or with another one
//	step-order          a step that starts inside a step, or an event of a step outside one
//	tool-not-bridge     a tool_use whose tool is not one of the bridge's tools, whatever its status:
//	                    the CLI refuses a native tool and runs on, so the watch stops the run
//	stream-error        an error event
//	step-failed         a step_finish whose reason is not stop or tool-calls
//
// No event names the model, so the verdict reports none: the run's model is the one the vector asked
// for, the configuration's and the one-model catalog's, which the setup record checks. Started is
// the first step_start; Result is the last step_finish with reason stop, unless a step is open.
func Watch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return watch(r, model, BridgeToolNames(), kill)
}

// OpenWatch is Watch with the open list's tools in the place of the closed ones.
func OpenWatch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	var names []string
	for _, n := range bridgetools.NamesFor(true) {
		names = append(names, BridgeServer+"_"+n)
	}
	return watch(r, model, names, kill)
}

func watch(r io.Reader, model string, tools []string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	if err := models.ValidateName("opencode", model); err != nil {
		return streamwatch.Verdict{}, err
	}
	w := &watcher{tools: tools}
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
	v       streamwatch.Verdict
	session string
	steps   int
	open    bool
	tools   []string
}

// event is the part of a line the watch reads.
type event struct {
	Type      string          `json:"type"`
	SessionID *string         `json:"sessionID"`
	Part      json.RawMessage `json:"part"`
	Error     json.RawMessage `json:"error"`
}

type part struct {
	Tool   string                   `json:"tool"`
	Reason string                   `json:"reason"`
	State  *struct{ Status string } `json:"state"`
	Tokens json.RawMessage          `json:"tokens"`
	Cost   json.RawMessage          `json:"cost"`
}

func violation(reason string, line []byte, format string, a ...any) *streamwatch.Violation {
	return &streamwatch.Violation{Reason: reason, Detail: fmt.Sprintf(format, a...), Event: json.RawMessage(bytes.Clone(line))}
}

// event judges one line.
func (w *watcher) event(line []byte) *streamwatch.Violation {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(line, &obj); err != nil || obj == nil {
		return violation("unparseable-event", line, "the line is not a JSON object")
	}
	var typ *string
	if json.Unmarshal(obj["type"], &typ) != nil || typ == nil {
		return violation("unparseable-event", line, "the event has no string \"type\"")
	}
	var ev event
	if err := json.Unmarshal(line, &ev); err != nil {
		return violation("unparseable-event", line, "the event's fields are not the measured ones: %v", err)
	}
	if !w.v.Started && ev.Type != "step_start" && !startupError(ev) {
		return violation("event-before-start", line, "a %s event came before the first step_start", ev.Type)
	}
	switch ev.Type {
	case "step_start", "text", "tool_use", "step_finish", "error":
	default:
		return violation("unknown-event", line, "the event type %q was not measured on %s", ev.Type, PinnedVersion)
	}
	if ev.SessionID == nil || *ev.SessionID == "" {
		return violation("session-changed", line, "a %s event has no sessionID", ev.Type)
	}
	if w.session == "" {
		w.session = *ev.SessionID
	} else if *ev.SessionID != w.session {
		return violation("session-changed", line, "the run's session is %s and an event names %s", w.session, *ev.SessionID)
	}
	if ev.Type == "error" {
		return violation("stream-error", line, "the CLI reported an error on the stream: %s", errorText(ev.Error))
	}
	var p part
	if len(ev.Part) > 0 && json.Unmarshal(ev.Part, &p) != nil {
		return violation("unparseable-event", line, "the %s event's part is not a JSON object", ev.Type)
	}
	switch ev.Type {
	case "step_start":
		if w.open {
			return violation("step-order", line, "step %d starts before step %d ends", w.steps+1, w.steps)
		}
		w.v.Started = true
		w.steps, w.open = w.steps+1, true
		w.v.Result = nil
	case "text":
		if !w.open {
			return violation("step-order", line, "a text event outside a step")
		}
	case "tool_use":
		if !slices.Contains(w.tools, p.Tool) {
			status := ""
			if p.State != nil {
				status = p.State.Status
			}
			return violation("tool-not-bridge", line, "the model asked for the tool %q (status %q): only the bridge's tools %q may be used",
				truncate(p.Tool), truncate(status), w.tools)
		}
		if !w.open {
			return violation("step-order", line, "a tool_use event outside a step")
		}
	case "step_finish":
		if !w.open {
			return violation("step-order", line, "a step ends that never started")
		}
		w.open = false
		switch p.Reason {
		case "stop":
			usage, _ := json.Marshal(map[string]json.RawMessage{"tokens": orNull(p.Tokens), "cost": orNull(p.Cost)})
			w.v.Result = &streamwatch.Result{Subtype: "step_finish", NumTurns: w.steps, Usage: usage}
		case "tool-calls":
			w.v.Result = nil
		default:
			if twice(line) {
				return violation("duplicate-field", line, "step %d finished with a field given twice", w.steps)
			}
			v := violation("step-failed", line, "step %d finished with reason %q", w.steps, truncate(p.Reason))
			v.Finish = p.Reason
			return v
		}
	}
	return nil
}

// startupError says whether ev is the CLI's error in the form of the one measured before any step.
func startupError(ev event) bool {
	var e struct {
		Name string
		Data map[string]any
	}
	return ev.Type == "error" && json.Unmarshal(ev.Error, &e) == nil && e.Name != "" && e.Data != nil
}

// twice says whether an object of the line gives a field twice, its case aside, as the decoder sets it.
func twice(line []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(line))
	var value func() bool
	value = func() bool {
		t, err := dec.Token()
		d, ok := t.(json.Delim)
		if err != nil || !ok {
			return false
		}
		seen := map[string]bool{}
		for dec.More() {
			if d == '{' {
				k, _ := dec.Token()
				name := strings.ToLower(fmt.Sprint(k))
				if seen[name] {
					return true
				}
				seen[name] = true
			}
			if value() {
				return true
			}
		}
		_, _ = dec.Token()
		return false
	}
	return value()
}

func orNull(b json.RawMessage) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage("null")
	}
	return b
}

// errorText is the CLI's own words of an error event, cut to 300 bytes: they go into the attempt's
// reason, where a refused key or an unknown model must be recognizable.
func errorText(raw json.RawMessage) string {
	var e struct {
		Name    string `json:"name"`
		Message string `json:"message"`
		Data    struct {
			Message string `json:"message"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return truncate(string(raw))
	}
	switch {
	case e.Data.Message != "":
		return truncate(e.Name + ": " + e.Data.Message)
	case e.Message != "":
		return truncate(e.Name + ": " + e.Message)
	}
	return truncate(string(raw))
}

func truncate(s string) string {
	if len(s) > 300 {
		return s[:300]
	}
	return s
}
