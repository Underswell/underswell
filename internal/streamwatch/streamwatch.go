// Package streamwatch is the engine's event watch (orders O7 and O10): it reads every event of
// Claude Code's stream-json output while the attempt runs and stops the attempt at the first thing
// that must never happen. It is pure: it reads an io.Reader and calls one callback, so the engine
// and the fast tests drive the same code.
//
// What fails the attempt, each with a reason that is stored with the offending event:
//
//	unparseable-event   a line that is not a JSON object with a string "type" (fails closed)
//	event-too-large     an event over 16 MiB
//	init-tools          the init event's tool list is not exactly the bridge tools
//	init-mcp-servers    the init event lists an MCP server other than the bridge
//	event-before-init   an assistant event before the init event
//	api-error           an assistant event that Claude Code flags as an API error message
//	                    with the model "<synthetic>"; the detail is its text
//	tool-not-bridge     a block whose type contains "tool_use" and whose name is not mcp__bridge__*
//	model-off-ladder    a reported model (init, assistant, or a key of the result's modelUsage)
//	                    that is not an exact full ID of the approved catalog (models.Allowed)
//	model-changed       a catalog model that differs from the one first reported, or (WatchModel)
//	                    a reported model or a modelUsage key other than the selection's model
//	model-unreported    an init event without a string "model", an assistant event without
//	                    "message.model" (an API error message keeps api-error), or a result that
//	                    is not an error and has no non-empty object "modelUsage"
//
// Judging stays strict on purpose: a refusal that turns out to be a false alarm is
// reported to the project manager; the watch is not loosened to make a run green.
package streamwatch

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"underswell/internal/bridgetools"
	"underswell/internal/models"
)

// MaxEvent is the cap of one event line.
const MaxEvent = 16 << 20

// apiErrorMax is the most bytes of an API error message's text kept as the detail.
const apiErrorMax = 300

// Violation is what stopped the attempt: a reason, a sentence, and the exact line read.
type Violation struct {
	Reason string
	Detail string
	Event  json.RawMessage // the raw line; not valid JSON when the line was not JSON
	Finish string          // the finish reason of a failed OpenCode step, as the watch decoded it
}

// Settled is a finished stream that is read whole: its watch goes on past every violation that Past lets by.
type Settled struct {
	io.Reader
	Past func(Violation) bool
}

// Stops says whether the watch that reads r ends at v.
func Stops(r io.Reader, v Violation) bool {
	s, ok := r.(Settled)
	return !ok || !s.Past(v)
}

// EventJSON is the offending event as valid JSON: the line itself when it parses, else
// the line as a JSON string.
func (v Violation) EventJSON() json.RawMessage {
	if json.Valid(v.Event) {
		return v.Event
	}
	b, _ := json.Marshal(string(v.Event))
	return b
}

// Result is the CLI's final "result" event, the parts the engine keeps.
type Result struct {
	Subtype  string
	IsError  bool
	NumTurns int
	Usage    json.RawMessage
}

// Verdict is everything the watch learned. Violation is nil for a run that stayed inside
// the rules; Result is nil when the stream ended before a result event.
type Verdict struct {
	InitTools   []string
	InitServers []json.RawMessage
	Model       string
	Violation   *Violation
	Result      *Result
	Events      int // lines read, the offending one included
	// Started is set by a watch whose CLI reports no tool list at its start (Codex's
	// thread.started); Claude's start is its init event, whose tools are InitTools.
	Started bool
}

// Watch reads events from r until the stream ends, a read fails, or an event breaks a rule.
// expected is the tool list the init event must carry. On a violation it calls kill once,
// before it returns, and reads no further. A read error is returned as err with the verdict
// so far; it is not a violation.
func Watch(r io.Reader, expected []string, kill func(Violation)) (Verdict, error) {
	return WatchModel(r, expected, "", kill)
}

// WatchModel is Watch for a run whose selection names its model: a reported model other than model
// kills the run at the first event that reports it, the init event included, and so does a key of the
// result's modelUsage other than model. The first reported model is still the verdict's. model "" is
// Watch.
func WatchModel(r io.Reader, expected []string, model string, kill func(Violation)) (Verdict, error) {
	w := &watcher{expected: sortedCopy(expected), want: model}
	br := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := ReadEvent(br)
		if len(bytes.TrimSpace(line)) > 0 {
			w.v.Events++
			if viol := w.event(bytes.TrimSpace(line)); viol != nil && Stops(r, *viol) {
				w.v.Violation = viol
				kill(*viol)
				return w.v, nil
			}
		} else if errors.Is(err, ErrTooLarge) {
			viol := &Violation{Reason: "event-too-large", Detail: fmt.Sprintf("an event is over %d bytes", MaxEvent), Event: json.RawMessage(`"(over the cap)"`)}
			w.v.Events++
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

// ErrTooLarge is ReadEvent's error for a line over MaxEvent.
var ErrTooLarge = errors.New("event too large")

// ReadEvent reads one line of at most MaxEvent bytes. At end of input it returns what it has
// with io.EOF; a longer line is discarded with ErrTooLarge. The Codex watch reads with it too.
func ReadEvent(br *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		chunk, isPrefix, err := br.ReadLine()
		if err != nil {
			return line, err
		}
		line = append(line, chunk...)
		if len(line) > MaxEvent {
			_, _ = br.Discard(br.Buffered())
			return nil, ErrTooLarge
		}
		if !isPrefix {
			return line, nil
		}
	}
}

type watcher struct {
	expected []string
	want     string // the selection's model; "" checks the catalog and the first model only
	v        Verdict
	sawInit  bool
}

func sortedCopy(s []string) []string {
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}

func (w *watcher) violation(reason string, line []byte, format string, a ...any) *Violation {
	return &Violation{Reason: reason, Detail: fmt.Sprintf(format, a...), Event: json.RawMessage(bytes.Clone(line))}
}

// event judges one line.
func (w *watcher) event(line []byte) *Violation {
	var ev map[string]any
	if err := json.Unmarshal(line, &ev); err != nil || ev == nil {
		return w.violation("unparseable-event", line, "the line is not a JSON object")
	}
	typ, ok := ev["type"].(string)
	if !ok {
		return w.violation("unparseable-event", line, "the event has no string \"type\"")
	}
	if viol := w.tools(ev, line); viol != nil {
		return viol
	}
	switch {
	case typ == "system" && ev["subtype"] == "init":
		return w.init(ev, line)
	case typ == "assistant":
		if !w.sawInit {
			return w.violation("event-before-init", line, "an assistant event came before the init event")
		}
		if text, ok := apiErrorText(ev); ok {
			return w.violation("api-error", line, "%s", text)
		}
		msg, _ := ev["message"].(map[string]any)
		model, present := msg["model"]
		if !present {
			return w.violation("model-unreported", line, "an assistant event has no message.model")
		}
		return w.model(model, line)
	case typ == "result":
		return w.result(ev, line)
	}
	return nil
}

// apiErrorText reports whether ev is an API error message that Claude Code wrote itself: the
// flag is_api_error_message at the top level or inside "message", and the model "<synthetic>".
// It returns the text of the message's text blocks, cut to apiErrorMax bytes, or "(no text)".
func apiErrorText(ev map[string]any) (string, bool) {
	msg, _ := ev["message"].(map[string]any)
	flagged := ev["is_api_error_message"] == true || msg["is_api_error_message"] == true
	if !flagged || msg["model"] != "<synthetic>" {
		return "", false
	}
	var parts []string
	blocks, _ := msg["content"].([]any)
	for _, b := range blocks {
		block, _ := b.(map[string]any)
		if block["type"] != "text" {
			continue
		}
		if s, ok := block["text"].(string); ok {
			parts = append(parts, s)
		}
	}
	text := strings.Join(parts, " ")
	if text == "" {
		text = "(no text)"
	}
	if len(text) > apiErrorMax {
		cut := apiErrorMax
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
	}
	return text, true
}

// tools finds every block whose type contains "tool_use", at any depth of any event, and
// refuses one whose name is not a bridge tool. Plain text that mentions tool_use is a
// string, not a block, and is never looked at.
func (w *watcher) tools(v any, line []byte) *Violation {
	switch x := v.(type) {
	case map[string]any:
		if typ, ok := x["type"].(string); ok && strings.Contains(strings.ToLower(typ), "tool_use") {
			name, _ := x["name"].(string)
			if !strings.HasPrefix(name, bridgetools.ToolPrefix) || len(name) == len(bridgetools.ToolPrefix) {
				return w.violation("tool-not-bridge", line, "%s of %q: only %s* tools are allowed", typ, name, bridgetools.ToolPrefix)
			}
		}
		for _, child := range x {
			if viol := w.tools(child, line); viol != nil {
				return viol
			}
		}
	case []any:
		for _, child := range x {
			if viol := w.tools(child, line); viol != nil {
				return viol
			}
		}
	}
	return nil
}

func (w *watcher) init(ev map[string]any, line []byte) *Violation {
	w.sawInit = true
	var tools []string
	if list, ok := ev["tools"].([]any); ok {
		for _, t := range list {
			s, _ := t.(string)
			tools = append(tools, s)
		}
	}
	w.v.InitTools = tools
	if servers, ok := ev["mcp_servers"].([]any); ok {
		for _, s := range servers {
			b, _ := json.Marshal(s)
			w.v.InitServers = append(w.v.InitServers, b)
		}
	}
	if !slices.Equal(sortedCopy(tools), w.expected) {
		return w.violation("init-tools", line, "the init event lists tools %v, want exactly %v", tools, w.expected)
	}
	if servers, ok := ev["mcp_servers"].([]any); ok {
		for _, s := range servers {
			if m, _ := s.(map[string]any); m["name"] != bridgetools.ServerName {
				return w.violation("init-mcp-servers", line, "the init event lists the MCP server %v: only %q is allowed", m["name"], bridgetools.ServerName)
			}
		}
	}
	model, ok := ev["model"].(string)
	if !ok {
		return w.violation("model-unreported", line, "the init event has no string model")
	}
	return w.model(model, line)
}

// listed accepts the model asked, a name of the person's list too, and the approved catalog.
func (w *watcher) listed(id string) error {
	if id != "" && id == w.want {
		return nil
	}
	return models.Validate(id)
}

// model checks one reported model against the approved catalog and against the first one reported.
func (w *watcher) model(reported any, line []byte) *Violation {
	id, _ := reported.(string)
	if err := w.listed(id); err != nil {
		return w.violation("model-off-ladder", line, "%v", err)
	}
	if w.v.Model == "" {
		w.v.Model = id
	} else if w.v.Model != id {
		return w.violation("model-changed", line, "the model changed from %q to %q during the run", w.v.Model, id)
	}
	if w.want != "" && id != w.want {
		return w.violation("model-changed", line, "the run reported model %s; its selection is %s", id, w.want)
	}
	return nil
}

func (w *watcher) result(ev map[string]any, line []byte) *Violation {
	res := &Result{}
	res.Subtype, _ = ev["subtype"].(string)
	res.IsError, _ = ev["is_error"].(bool)
	if n, ok := ev["num_turns"].(float64); ok {
		res.NumTurns = int(n)
	}
	if usage, ok := ev["usage"]; ok {
		res.Usage, _ = json.Marshal(usage)
	}
	w.v.Result = res
	byModel, _ := ev["modelUsage"].(map[string]any)
	if !res.IsError && len(byModel) == 0 {
		return w.violation("model-unreported", line, "a success result names no model in modelUsage")
	}
	for id := range byModel {
		if err := w.listed(id); err != nil {
			return w.violation("model-off-ladder", line, "modelUsage of the result names %v", err)
		}
		if w.want != "" && id != w.want {
			return w.violation("model-changed", line, "modelUsage of the result names %s; its selection is %s", id, w.want)
		}
	}
	return nil
}
