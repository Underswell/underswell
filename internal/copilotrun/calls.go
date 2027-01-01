package copilotrun

import (
	"encoding/json"
	"slices"

	"underswell/internal/bridgetools"
	"underswell/internal/streamwatch"
)

// The states of a tool call by its id.
const (
	asked = iota + 1
	started
	closed
)

type callData struct {
	ID       string `json:"toolCallId"`
	Tool     string `json:"toolName"`
	Server   string `json:"mcpServerName"`
	Model    string `json:"model"`
	API      string `json:"apiCallId"`
	Requests []struct {
		ID   string `json:"toolCallId"`
		Name string `json:"name"`
	} `json:"toolRequests"`
}

// call judges an answer's tool requests and each call's start and end.
func (w *watcher) call(ev event, line []byte) *streamwatch.Violation {
	if w.calls == nil {
		w.calls, w.apis = map[string]int{}, map[string]bool{}
	}
	var d callData
	if json.Unmarshal(ev.Data, &d) != nil {
		return stop("unparseable-event", line, "the data of "+ev.Type+" is not as measured")
	}
	notBridge := stop("tool-not-bridge", line, "a tool that is not allowed: only the bridge's tools may be used")
	order := stop("call-order", line, "a tool call out of order: "+ev.Type)
	switch ev.Type {
	case "assistant.message":
		if d.API == "" || !w.apis[d.API] { // one call to a model may say two messages
			w.apis[d.API] = true
			w.answers++
		}
		if w.model == "auto" && modelName.MatchString(d.Model) {
			w.v.Model = "copilot/" + d.Model // what a stopped turn is told by
		}
		for _, q := range d.Requests {
			if !slices.Contains(w.tools, q.Name) {
				return notBridge
			}
			if q.ID == "" || w.calls[q.ID] != 0 {
				return order
			}
			w.calls[q.ID] = asked
		}
	case "tool.execution_start":
		if !slices.Contains(w.tools, d.Tool) || d.Server != bridgetools.ServerName {
			return notBridge
		}
		if w.calls[d.ID] != asked {
			return order
		}
		w.calls[d.ID] = started
	case "tool.execution_complete":
		// an asked call that the program refused may end without a start
		if w.calls[d.ID] == 0 || w.calls[d.ID] == closed {
			return order
		}
		w.calls[d.ID] = closed
	}
	return nil
}

// open says whether an asked call was never closed.
func (w *watcher) open() bool {
	for _, s := range w.calls {
		if s != closed {
			return true
		}
	}
	return false
}
