package prep

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
)

// DecodeProbeResult reads the container's standard output strictly: exactly one object with the three fields, each once
// (a field that is absent, repeated, null or unknown is refused), a status that is 0 or an HTTP status, a class of the
// closed set exactly when the index was not reached, and nothing after the object but white space.
func DecodeProbeResult(b []byte) (ProbeResult, error) {
	var r ProbeResult
	bad := errors.New("prep: the probe's answer is not the closed form")
	d := json.NewDecoder(bytes.NewReader(b))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return ProbeResult{}, bad
	}
	seen := map[string]bool{}
	for d.More() {
		tok, err := d.Token()
		key, ok := tok.(string)
		key = strings.ToLower(key)
		if err != nil || !ok || seen[key] {
			return ProbeResult{}, bad
		}
		seen[key] = true
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil || string(raw) == "null" {
			return ProbeResult{}, bad
		}
		switch key {
		case "reached":
			err = json.Unmarshal(raw, &r.Reached)
		case "status":
			err = json.Unmarshal(raw, &r.Status)
		case "class":
			err = json.Unmarshal(raw, &r.Class)
		default:
			err = bad
		}
		if err != nil {
			return ProbeResult{}, bad
		}
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') || len(seen) != 3 {
		return ProbeResult{}, bad
	}
	if _, err := d.Token(); err != io.EOF {
		return ProbeResult{}, bad
	}
	switch {
	case r.Reached && (r.Class != "" || r.Status < 100 || r.Status > 599):
		return ProbeResult{}, bad
	case !r.Reached && (r.Status != 0 || !slices.Contains(ProbeClasses, r.Class)):
		return ProbeResult{}, bad
	}
	return r, nil
}
