package tdd

import "fmt"

// The reader of a Swift Testing event stream, ABI version 0, one JSON record per line. This file decodes one record;
// the stream, the outcomes, the whole-run checks, the binding and the xUnit match follow in their own files.

// SwiftTest is a test record: id, name, kind (function or suite), the _filePath of its source location, and isParameterized.
type SwiftTest struct {
	ID, Name, Kind, File string
	Parameterized        bool
}

// SwiftEvent is an event record: kind, test id, instant (seconds since 1970), message texts and, for an issue, whether it is
// known and whether it was thrown (_error).
type SwiftEvent struct {
	Kind, TestID  string
	At            float64
	Texts         []string
	Known, Thrown bool
}

var swiftKinds = map[string]bool{"runStarted": true, "testStarted": true, "testEnded": true, "testSkipped": true, "issueRecorded": true, "runEnded": true}

func swiftStr(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func swiftTestRecord(p map[string]any) (SwiftTest, error) {
	t := SwiftTest{ID: swiftStr(p, "id"), Name: swiftStr(p, "name"), Kind: swiftStr(p, "kind")}
	par, isBool := p["isParameterized"].(bool)
	loc, _ := p["sourceLocation"].(map[string]any)
	if t.ID == "" || t.Name == "" || !isBool || (t.Kind != "function" && t.Kind != "suite") {
		return SwiftTest{}, fmt.Errorf("a test record with no id, name, kind or isParameterized")
	}
	t.Parameterized, t.File = par, swiftStr(loc, "_filePath")
	return t, nil
}

func swiftEventRecord(p map[string]any) (SwiftEvent, error) {
	e := SwiftEvent{Kind: swiftStr(p, "kind"), TestID: swiftStr(p, "testID")}
	if !swiftKinds[e.Kind] {
		return SwiftEvent{}, fmt.Errorf("unknown event kind %q", e.Kind)
	}
	in, _ := p["instant"].(map[string]any)
	e.At, _ = in["since1970"].(float64)
	msgs, _ := p["messages"].([]any)
	for _, m := range msgs {
		mm, _ := m.(map[string]any)
		e.Texts = append(e.Texts, swiftStr(mm, "text"))
	}
	if e.Kind == "issueRecorded" {
		is, ok := p["issue"].(map[string]any)
		if !ok {
			return SwiftEvent{}, fmt.Errorf("an issue event with no issue")
		}
		e.Known = is["isKnown"] == true
		_, e.Thrown = is["_error"]
	}
	return e, nil
}
