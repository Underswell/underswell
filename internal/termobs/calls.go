package termobs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// The bounds of the tool-call print.
const (
	MaxCalls      = 256 // calls kept per attempt; later ones are only counted
	MaxCallResult = 200 // bytes of a result text kept, its start
	maxCallText   = 512 // bytes of a tool name or path argument kept, its start
)

// Call is one tool call as printed: the tool's name, its path argument, its status, whether it
// failed, and the start of its result text. No other argument of the call is kept.
type Call struct {
	Tool    string  `json:"tool"`
	Path    string  `json:"path,omitempty"`
	Status  string  `json:"status"`
	IsError *bool   `json:"is_error,omitempty"`
	Result  *string `json:"result,omitempty"`
}

// Calls decodes, in memory, the tool calls of one attempt's stdout lines: Claude's tool_use blocks
// paired with their tool_result by tool_use_id, Codex's mcp_tool_call items by item id. It makes no
// judgment; nothing it produces reaches the ledger, the evidence, a gate or a verdict.
type Calls struct {
	runtime string
	calls   []Call
	byID    map[string]int
	omitted int
	// skipped are the ids of the calls only counted, at most MaxCalls of them, so that the later
	// events of one omitted call (Codex's completed after its started, a repeat) do not count it again.
	skipped   map[string]bool
	malformed int
}

// NewCalls returns a call decoder for "claude" or "codex".
func NewCalls(runtime string) (*Calls, error) {
	if runtime != "claude" && runtime != "codex" && runtime != "opencode" && runtime != "copilot" {
		return nil, fmt.Errorf("termobs: unknown runtime %q", runtime)
	}
	return &Calls{runtime: runtime, byID: map[string]int{}, skipped: map[string]bool{}}, nil
}

// callEvent holds the allowlisted fields of both runtimes' lines that name a tool call.
type callEvent struct {
	Type    string `json:"type"`
	Message *struct {
		Content []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     *pathArgument   `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			IsError   bool            `json:"is_error"`
			Content   json.RawMessage `json:"content"`
		} `json:"content"`
	} `json:"message"`
	Item *struct {
		ID        string        `json:"id"`
		Type      string        `json:"type"`
		Tool      string        `json:"tool"`
		Arguments *pathArgument `json:"arguments"`
		Status    string        `json:"status"`
		Result    *struct {
			Content []textBlock `json:"content"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	} `json:"item"`
}

type pathArgument struct {
	Path *string `json:"path"`
}

type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Line decodes one stdout line; a line that is not JSON is counted as malformed.
func (c *Calls) Line(line []byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return
	}
	if c.runtime == "opencode" {
		c.opencode(line)
		return
	}
	if c.runtime == "copilot" {
		c.copilot(line)
		return
	}
	var ev callEvent
	if err := json.Unmarshal(line, &ev); err != nil {
		c.malformed++
		return
	}
	if c.runtime == "claude" {
		c.claude(ev)
		return
	}
	c.codex(ev)
}

func (c *Calls) claude(ev callEvent) {
	if ev.Message == nil {
		return
	}
	for _, b := range ev.Message.Content {
		switch {
		case ev.Type == "assistant" && b.Type == "tool_use":
			c.add(b.ID, Call{Tool: shown(b.Name, maxCallText), Path: pathOf(b.Input), Status: "requested"})
		case ev.Type == "user" && b.Type == "tool_result":
			i, ok := c.byID[b.ToolUseID]
			if !ok {
				continue
			}
			status := "completed"
			if b.IsError {
				status = "error"
			}
			c.settle(i, status, b.IsError, resultText(b.Content))
		}
	}
}

func (c *Calls) codex(ev callEvent) {
	it := ev.Item
	if it == nil || it.Type != "mcp_tool_call" {
		return
	}
	i, ok := c.byID[it.ID]
	if !ok {
		if !c.add(it.ID, Call{Tool: shown(it.Tool, maxCallText), Path: pathOf(it.Arguments), Status: shown(it.Status, maxCallText)}) {
			return
		}
		i = c.byID[it.ID]
	}
	c.calls[i].Path = pathOf(it.Arguments)
	if ev.Type != "item.completed" {
		c.calls[i].Status = shown(it.Status, maxCallText)
		return
	}
	var text string
	if it.Error != nil {
		text = it.Error.Message
	} else if it.Result != nil {
		text = joinText(it.Result.Content)
	}
	c.settle(i, shown(it.Status, maxCallText), it.Error != nil, text)
}

// add keeps a new call under its id, or only counts it past MaxCalls: once per call while at most
// MaxCalls omitted ids are remembered; past those, each event of a further id counts, so the count
// stays bounded in memory and is then an upper bound.
func (c *Calls) add(id string, call Call) bool {
	if _, seen := c.byID[id]; seen || c.skipped[id] {
		return false
	}
	if len(c.calls) >= MaxCalls {
		c.omitted++
		if len(c.skipped) < MaxCalls {
			c.skipped[id] = true
		}
		return false
	}
	c.byID[id] = len(c.calls)
	c.calls = append(c.calls, call)
	return true
}

func (c *Calls) settle(i int, status string, isError bool, text string) {
	result := shown(text, MaxCallResult)
	c.calls[i].Status = status
	c.calls[i].IsError = &isError
	c.calls[i].Result = &result
}

// Counts are the calls kept, the calls only counted past MaxCalls, and the lines that were not JSON.
func (c *Calls) Counts() (n, omitted, malformed int) {
	return len(c.calls), c.omitted, c.malformed
}

// Encode is one JSON line per call, in the order the calls were requested.
func (c *Calls) Encode() []byte {
	var b bytes.Buffer
	for _, call := range c.calls {
		line, _ := json.Marshal(call)
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.Bytes()
}

// shown is s when it is shown safe, its first n bytes and the mark when longer, else Omitted. The
// whole text is checked, not only the part kept.
func shown(s string, n int) string {
	if !safe(s) {
		return Omitted
	}
	if len(s) > n {
		return keepStart(s, n) + TruncatedMark
	}
	return s
}

func pathOf(a *pathArgument) string {
	if a == nil || a.Path == nil {
		return ""
	}
	return shown(*a.Path, maxCallText)
}

// resultText is a Claude tool_result's content: a string, or the text of its text blocks.
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []textBlock
	if json.Unmarshal(raw, &blocks) == nil {
		return joinText(blocks)
	}
	return ""
}

func joinText(blocks []textBlock) string {
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}
