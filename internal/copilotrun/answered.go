package copilotrun

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"slices"

	"underswell/internal/streamwatch"
)

// answered takes gen_ai.response.model of each chat span: how many calls tell it, and the names,
// the last answer's name last.
// A file that cannot be read to its end as JSON lines tells nothing.
func answered(otel io.Reader) (named int, names []string) {
	names = []string{}
	if otel == nil {
		return 0, names
	}
	br := bufio.NewReader(otel)
	for {
		line, err := streamwatch.ReadEvent(br)
		var s struct {
			Type       string         `json:"type"`
			Attributes map[string]any `json:"attributes"`
		}
		if line = bytes.TrimSpace(line); len(line) > 0 && json.Unmarshal(line, &s) != nil || err != nil && err != io.EOF {
			return 0, []string{}
		}
		name, _ := s.Attributes["gen_ai.response.model"].(string)
		if s.Type == "span" && s.Attributes["gen_ai.operation.name"] == "chat" && modelName.MatchString(name) {
			named++
			names = append(slices.DeleteFunc(names, func(a string) bool { return a == name }), name)
		}
		if err != nil {
			return named, names
		}
	}
}
