package copilotrun

import (
	"encoding/json"

	"underswell/internal/bridgetools"
	"underswell/internal/streamwatch"
)

type setupData struct {
	SessionID string `json:"sessionId"`
	Version   string `json:"copilotVersion"`
	Selected  string `json:"selectedModel"`
	Server    string `json:"serverName"`
	Status    string `json:"status"`
	ToolCount int    `json:"toolCount"`
	Servers   []struct{ Name, Status string }
}

// setup judges the events that say how the program was started.
func (w *watcher) setup(ev event, line []byte) *streamwatch.Violation {
	var d setupData
	if json.Unmarshal(ev.Data, &d) != nil {
		return stop("unparseable-event", line, "the data of "+ev.Type+" is not as measured")
	}
	differs := stop("setup-differs", line, "the program is not set up as it was started: "+ev.Type)
	bridge := func(name string) bool { return name == bridgetools.ServerName && w.launch != "login" }
	switch ev.Type {
	case "session.start":
		if w.session != "" || d.SessionID == "" {
			return stop("session-changed", line, "a second session, or one with no id")
		}
		w.session = d.SessionID
		if d.Version != PinnedVersion || d.Selected != w.model {
			return differs
		}
	case "session.model_change":
		if w.model != "auto" {
			return stop("model-changed", line, "the model was changed, and one was asked by name")
		}
	case "session.mcp_server_status_changed":
		if !bridge(d.Server) && d.Status != "disabled" {
			return differs
		}
	case "session.mcp_server_tools_loaded":
		if !bridge(d.Server) || d.ToolCount != len(w.tools) {
			return differs
		}
		w.loaded = true
	case "session.mcp_servers_loaded":
		for _, s := range d.Servers {
			if bridge(s.Name) && s.Status == "connected" {
				w.listed = true
			} else if s.Status != "disabled" {
				return differs
			}
		}
	case "model.call_start":
		if w.session == "" || w.launch != "login" && !(w.loaded && w.listed) {
			return differs
		}
		w.v.Started = true
	}
	return nil
}
