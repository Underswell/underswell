package termobs

import "encoding/json"

// The Copilot runtime's lines (K14, measured on the pinned 1.0.129): assistant.message and its
// tool requests, the two tool.execution events, session.error, abort, result and the launcher's
// own uw.copilot_end. Nothing else is decoded.

// copilotEvent holds the allowlisted fields of a Copilot line.
type copilotEvent struct {
	Type     string
	Exit     *int
	ExitCode *int
	Data     struct {
		Content      string
		Reason       string
		ErrorType    string
		ToolCallID   string
		ToolName     string
		Success      bool
		Arguments    *pathArgument
		ToolRequests []struct {
			ToolCallID string
			Name       string
			Arguments  *pathArgument
		}
		Result *struct{ Content string }
		Error  *struct{ Message string }
	}
}

// copilot: the terminal event is the launcher's line, or the CLI's result when there is none; it
// keeps the kind of an error or an abort that was told before it.
func (d *Decoder) copilot(line []byte) {
	var ev copilotEvent
	if err := json.Unmarshal(line, &ev); err != nil {
		d.malformed++
		return
	}
	switch ev.Type {
	case "assistant.message":
		if ev.Data.Content != "" {
			d.message(ev.Data.Content)
		}
	case "session.error":
		d.terminal(&Terminal{Type: ev.Type, Subtype: ev.Data.ErrorType}, nil)
	case "abort":
		d.terminal(&Terminal{Type: ev.Type, Subtype: ev.Data.Reason}, nil)
	case "result":
		d.copilotEnd(ev.Type, ev.ExitCode)
	case "uw.copilot_end":
		d.copilotEnd(ev.Type, ev.Exit)
	}
}

func (d *Decoder) copilotEnd(typ string, exit *int) {
	t := &Terminal{Type: typ}
	if d.term != nil {
		t.Subtype = d.term.Subtype
	}
	if exit != nil {
		bad := *exit != 0
		t.IsError = &bad
	}
	d.terminal(t, nil)
}

// copilot: a call is kept when it is asked or started, under its id; its complete event settles it.
func (c *Calls) copilot(line []byte) {
	var ev copilotEvent
	if err := json.Unmarshal(line, &ev); err != nil {
		c.malformed++
		return
	}
	switch p := ev.Data; ev.Type {
	case "assistant.message":
		for _, q := range p.ToolRequests {
			c.add(q.ToolCallID, Call{Tool: shown(q.Name, maxCallText), Path: pathOf(q.Arguments), Status: "requested"})
		}
	case "tool.execution_start":
		c.add(p.ToolCallID, Call{Tool: shown(p.ToolName, maxCallText), Path: pathOf(p.Arguments), Status: "requested"})
	case "tool.execution_complete":
		i, ok := c.byID[p.ToolCallID]
		if !ok {
			return
		}
		status, text := "completed", ""
		if p.Result != nil {
			text = p.Result.Content
		}
		if !p.Success {
			status = "error"
		}
		if p.Error != nil {
			text = p.Error.Message
		}
		c.settle(i, status, !p.Success, text)
	}
}
