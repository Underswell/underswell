package tdd

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// SwiftRun is a decoded stream; Late is set when a test record follows an event.
type SwiftRun struct {
	Tests  []SwiftTest
	Events []SwiftEvent
	Late   bool
}

// ParseSwiftStream decodes every line: version 0, kind test or event, and the fields the checks read. A blank line, an unknown
// event kind or a malformed record is an error naming its line.
func ParseSwiftStream(raw []byte) (SwiftRun, error) {
	var run SwiftRun
	for i, line := range bytes.Split(bytes.TrimSuffix(raw, []byte{10}), []byte{10}) {
		var rec map[string]any
		err := json.Unmarshal(line, &rec)
		p, ok := rec["payload"].(map[string]any)
		if v, isNum := rec["version"].(float64); err == nil && (!ok || !isNum || v != 0) {
			err = fmt.Errorf("no payload or not version 0")
		}
		if err == nil {
			switch rec["kind"] {
			case "test":
				var t SwiftTest
				t, err = swiftTestRecord(p)
				run.Late = run.Late || len(run.Events) > 0
				run.Tests = append(run.Tests, t)
			case "event":
				var e SwiftEvent
				e, err = swiftEventRecord(p)
				run.Events = append(run.Events, e)
			default:
				err = fmt.Errorf("kind %v is neither test nor event", rec["kind"])
			}
		}
		if err != nil {
			return SwiftRun{}, fmt.Errorf("swift stream line %d: %v", i+1, err)
		}
	}
	return run, nil
}
