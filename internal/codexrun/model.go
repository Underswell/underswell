package codexrun

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"underswell/internal/models"
)

// CheckModel is the per-turn model check: it reads the codex exec --json stream of a finished run
// and returns the number of turns, or an error that fails the run when any turn ran on a model
// other than model.
//
// Measured on 0.167.0: the stream names no model on a normal turn. When the server reports another
// model, the CLI adds an error item "model rerouted: A -> B (reason)" to the turn, goes on, and
// exits 0. So a turn passes when no event in it reports a reroute and every "model" field in it, at
// any depth, is model. A stream that is not all JSON, has no turn, or leaves a turn open cannot be
// judged and is refused.
func CheckModel(stream io.Reader, model string) (int, error) {
	if err := models.ValidateName("codex", model); err != nil {
		return 0, err
	}
	sc := bufio.NewScanner(stream)
	sc.Buffer(nil, 64<<20)
	turns, open := 0, false
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			return turns, fmt.Errorf("line %d of the stream is not JSON: %q", n, truncate(line))
		}
		switch ev["type"] {
		case "turn.started":
			if open {
				return turns, fmt.Errorf("line %d: turn %d starts before turn %d ends", n, turns+1, turns)
			}
			turns, open = turns+1, true
		case "turn.completed", "turn.failed":
			if !open {
				return turns, fmt.Errorf("line %d: a turn ends that never started", n)
			}
			open = false
		}
		if _, why := otherModel(line, ev, model); why != "" {
			return turns, fmt.Errorf("turn %d ran on another model (%s): %s", turns, why, truncate(line))
		}
	}
	if err := sc.Err(); err != nil {
		return turns, err
	}
	if open {
		return turns, fmt.Errorf("turn %d never ended", turns)
	}
	if turns == 0 {
		return 0, errors.New("the stream has no turn")
	}
	return turns, nil
}

// otherModel says why one event shows a model other than model, with the watch's reason for it, or "" when it does not.
// A reported model on the Codex ladder is a change of model; any other one is off the ladder. A reroute is read only
// from the CLI's own error reports, and tool-call payloads are the agent's data. (checked)
func otherModel(line string, ev map[string]any, model string) (reason, why string) {
	if reportsReroute(ev) {
		return "model-rerouted", "a reroute is reported"
	}
	if got, ok := modelField(ev, model); ok {
		if id, _ := got.(string); models.ValidateCodexLadder(id) == nil {
			return "model-changed", fmt.Sprintf("model %q is reported", got)
		}
		return "model-off-ladder", fmt.Sprintf("model %q is reported", got)
	}
	return "", ""
}

// reportsReroute is true when the CLI itself reports a reroute: an event whose type names one,
// a top-level "error" event, or an item of type "error", whose message says so.
func reportsReroute(ev map[string]any) bool {
	typ, _ := ev["type"].(string)
	if namesReroute(typ) {
		return true
	}
	if typ == "error" {
		msg, _ := ev["message"].(string)
		return namesReroute(msg)
	}
	if item, _ := ev["item"].(map[string]any); item != nil && item["type"] == "error" {
		msg, _ := item["message"].(string)
		return namesReroute(msg)
	}
	return false
}

func namesReroute(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "rerout") || strings.Contains(s, "routed to")
}

// modelField finds a "model" field, at any depth, whose value is not model. The arguments and
// the result of an mcp_tool_call item are the agent's data and are not read.
func modelField(v any, model string) (any, bool) {
	switch v := v.(type) {
	case map[string]any:
		toolCall := v["type"] == "mcp_tool_call"
		for k, x := range v {
			if toolCall && (k == "arguments" || k == "result") {
				continue
			}
			if k == "model" && x != model {
				return x, true
			}
			if got, ok := modelField(x, model); ok {
				return got, true
			}
		}
	case []any:
		for _, x := range v {
			if got, ok := modelField(x, model); ok {
				return got, true
			}
		}
	}
	return nil, false
}

func truncate(s string) string {
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}
