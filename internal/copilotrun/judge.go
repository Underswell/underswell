package copilotrun

import (
	"bytes"
	"encoding/json"
	"slices"

	"underswell/internal/streamwatch"
)

type watcher struct {
	v             streamwatch.Verdict
	launch, model string // model without "copilot/"
	tools         []string
	session       string
	loaded        bool // the bridge's tools
	listed        bool // the servers
	answers       int
	calls         map[string]int
	apis          map[string]bool
	failure       *errorData // of session.error
	exit          *int       // of the result
	ended         bool       // our line was read
}

// errorData is what is kept of a session.error.
type errorData struct {
	Type    string `json:"errorType"`
	Message string `json:"message"`
}

func stop(reason string, line []byte, detail string) *streamwatch.Violation {
	return &streamwatch.Violation{Reason: reason, Detail: detail, Event: json.RawMessage(bytes.Clone(line))}
}

type event struct {
	Type    string          `json:"type"`
	AgentID *string         `json:"agentId"`
	Data    json.RawMessage `json:"data"`
}

func (w *watcher) event(line []byte) *streamwatch.Violation {
	var ev event
	if json.Unmarshal(line, &ev) != nil || ev.Type == "" {
		return stop("unparseable-event", line, "the line is not a JSON object with a type")
	}
	if ev.AgentID != nil {
		return stop("unknown-event", line, "a second agent sent "+ev.Type)
	}
	if w.ended || w.exit != nil && ev.Type != EndType {
		return stop("event-after-end", line, "a line after the end")
	}
	switch ev.Type {
	case "session.error":
		w.failure = &errorData{}
		if json.Unmarshal(ev.Data, w.failure) != nil {
			return stop("unparseable-event", line, "the error's data is not as measured")
		}
		return nil
	case "result":
		return w.result(line)
	case EndType:
		return w.end(line)
	case "session.start", "session.model_change", "session.mcp_server_status_changed",
		"session.mcp_server_tools_loaded", "session.mcp_servers_loaded", "model.call_start":
		return w.setup(ev, line)
	case "assistant.message", "tool.execution_start", "tool.execution_complete":
		return w.call(ev, line)
	}
	if slices.Contains(passedOver, ev.Type) {
		return nil
	}
	return stop("unknown-event", line, "Copilot said something this version does not know: "+ev.Type)
}
