package codexrun

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"underswell/internal/bridgetools"
)

// Items is what JudgeItems counted in a stream that passed: the bridge calls that succeeded, and the
// approved inert tools that ran, in order.
type Items struct {
	BridgeCalls int
	Inert       []string
}

// JudgeItems is the tool-event criterion of B2. It reads a finished codex exec --json stream and
// fails at the first item that is neither text (agent_message, reasoning), nor a call of a bridge
// tool on the bridge, nor one of the approved inert tools with exactly the event and the inert
// result measured on the pinned 0.167.0:
//
//	list_mcp_resources           server "codex", no arguments, completed with {"resources":[]}
//	list_mcp_resource_templates  server "codex", no arguments, completed with {"resourceTemplates":[]}
//	read_mcp_resource            server "bridge", arguments server "bridge" and a uri, failed with
//	                             the bridge's -32601 "method not found"
//
// request_user_input leaves no item on the stream (it is answered "unavailable in Default mode"
// and logged on stderr), so an item for it fails. A line that is not JSON fails too. Whether the
// run made a bridge call at all is the caller's judgment.
func JudgeItems(stream io.Reader) (Items, error) {
	var got Items
	sc := bufio.NewScanner(stream)
	sc.Buffer(nil, 64<<20)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var ev struct {
			Type string         `json:"type"`
			Item map[string]any `json:"item"`
		}
		if err := json.Unmarshal(line, &ev); err != nil {
			return got, fmt.Errorf("line %d of the stream is not JSON: %q", n, truncate(string(line)))
		}
		if !strings.HasPrefix(ev.Type, "item.") {
			continue
		}
		done := ev.Type == "item.completed"
		if err := judgeItem(ev.Item, done, &got, bridgetools.Names()); err != nil {
			return got, fmt.Errorf("line %d: %w: %s", n, err, truncate(string(line)))
		}
	}
	return got, sc.Err()
}

func judgeItem(item map[string]any, done bool, got *Items, names []string) error {
	switch item["type"] {
	case "agent_message", "reasoning":
		return nil
	case "mcp_tool_call":
	default:
		return fmt.Errorf("an item of type %v is not a bridge call", item["type"])
	}
	tool, _ := item["tool"].(string)
	if tool == "request_user_input" {
		return errors.New("request_user_input leaves no item on the measured stream")
	}
	if inert, ok := inertEvent(item, done); ok {
		if !reflect.DeepEqual(withoutID(item), inert) {
			return fmt.Errorf("the inert tool %s has another event or result than the one measured", tool)
		}
		if done {
			got.Inert = append(got.Inert, tool)
		}
		return nil
	}
	if item["server"] != "bridge" || !slices.Contains(names, tool) {
		return fmt.Errorf("a tool call that is not a bridge tool on the bridge")
	}
	if done && item["status"] == "completed" && item["error"] == nil && item["result"] != nil {
		got.BridgeCalls++
	}
	return nil
}

// inertEvent returns the exact event, without its id, that an approved inert tool must have.
func inertEvent(item map[string]any, done bool) (map[string]any, bool) {
	ev := map[string]any{"type": "mcp_tool_call", "tool": item["tool"], "result": nil, "error": nil, "status": "in_progress"}
	switch item["tool"] {
	case "list_mcp_resources", "list_mcp_resource_templates":
		ev["server"], ev["arguments"] = "codex", map[string]any{}
		if done {
			key := "resources"
			if item["tool"] == "list_mcp_resource_templates" {
				key = "resourceTemplates"
			}
			ev["status"] = "completed"
			ev["result"] = map[string]any{"structured_content": nil,
				"content": []any{map[string]any{"type": "text", "text": `{"` + key + `":[]}`}}}
		}
	case "read_mcp_resource":
		args, _ := item["arguments"].(map[string]any)
		uri, _ := args["uri"].(string)
		ev["server"], ev["arguments"] = "bridge", map[string]any{"server": "bridge", "uri": uri}
		if done {
			ev["status"] = "failed"
			ev["error"] = map[string]any{"message": "resources/read failed: resources/read failed for `bridge` (" + uri + "): Mcp error: -32601: method not found"}
		}
	default:
		return nil, false
	}
	return ev, true
}

func withoutID(item map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range item {
		if k != "id" {
			out[k] = v
		}
	}
	return out
}
