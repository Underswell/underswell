package copilotrun

import (
	"encoding/json"
	"io"
)

// EndType is the type of the launcher's own last line.
const EndType = "uw.copilot_end"

type endLine struct {
	Type         string           `json:"type"`
	Exit         int              `json:"exit"`
	Named        int              `json:"named"` // model calls that tell who answered
	Answered     []string         `json:"answered"`
	Credits      float64          `json:"credits,omitempty"`
	CreditsKnown bool             `json:"credits_known"`
	Usage        map[string]int64 `json:"usage,omitempty"`
}

// EndLine is the launcher's last line, from the telemetry and the usage file; either may be nil.
// Of them only numbers and names of models are taken.
func EndLine(exit int, otel io.Reader, usage []byte) []byte {
	e := endLine{Type: EndType, Exit: exit}
	e.Named, e.Answered = answered(otel)
	var u struct {
		Nano    *float64 `json:"totalNanoAiu"`
		Status  string   `json:"aiCreditsStatus"`
		Details map[string]struct {
			Count int64 `json:"tokenCount"`
		} `json:"tokenDetails"`
	}
	if json.Unmarshal(usage, &u) == nil {
		if u.Status == "complete" && u.Nano != nil {
			e.Credits, e.CreditsKnown = *u.Nano/1e9, true
		}
		if d := u.Details; d != nil { // "input" is without the cached tokens
			e.Usage = map[string]int64{"input_tokens": d["input"].Count, "output_tokens": d["output"].Count,
				"cache_read_input_tokens": d["cache_read"].Count}
		}
	}
	b, _ := json.Marshal(e) // strings and numbers only: no error
	return append(b, '\n')
}
