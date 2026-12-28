package termobs

import "encoding/json"

// The OpenCode runtime's lines (phase B F6, measured on the pinned 1.19.6): step_start, text,
// tool_use, step_finish and error, each with a part. Fields are matched by name, as encoding/json
// does without a tag; nothing else is decoded.

// opencodeEvent holds the allowlisted fields of an OpenCode line.
type opencodeEvent struct {
	Type string
	Part *struct {
		Text   string
		Reason string
		Tool   string
		CallID string
		State  *struct {
			Status string
			Input  *pathArgument
			Output string
			Error  string
		}
	}
}

// opencode: a text part is the last message; the last step_finish (its reason is the explicit stop
// reason) or error event is the terminal event.
func (d *Decoder) opencode(line []byte) {
	var ev opencodeEvent
	if err := json.Unmarshal(line, &ev); err != nil {
		d.malformed++
		return
	}
	switch {
	case ev.Type == "text" && ev.Part != nil:
		d.message(ev.Part.Text)
	case ev.Type == "step_finish":
		t := &Terminal{Type: ev.Type}
		var reason *string
		if ev.Part != nil {
			t.Subtype, reason = ev.Part.Reason, &ev.Part.Reason
		}
		d.terminal(t, reason)
	case ev.Type == "error":
		d.terminal(&Terminal{Type: ev.Type}, nil)
	}
}

// opencode: the CLI prints a tool_use line once, when the call has ended (completed or error), so
// each line is one whole call, kept under its callID.
func (c *Calls) opencode(line []byte) {
	var ev opencodeEvent
	if err := json.Unmarshal(line, &ev); err != nil {
		c.malformed++
		return
	}
	if ev.Type != "tool_use" || ev.Part == nil {
		return
	}
	p := ev.Part
	status, path, text := "", "", ""
	if p.State != nil {
		status, path, text = p.State.Status, pathOf(p.State.Input), p.State.Output
		if p.State.Error != "" {
			text = p.State.Error
		}
	}
	if !c.add(p.CallID, Call{Tool: shown(p.Tool, maxCallText), Path: path, Status: shown(status, maxCallText)}) {
		return
	}
	c.settle(c.byID[p.CallID], shown(status, maxCallText), status == "error", text)
}
