package planner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"underswell/internal/plan"
)

// exampleText is the example plan.json of the preamble: the real plan.Plan with the task's own values, written by encoding/json, so a
// quote, a backslash or a control byte in a value is escaped and the example decodes to the task's values (class C37). Lane and After
// carry no json tag, so the encoder would write them as keys: they are deleted.
func exampleText(base string, in Input) string {
	p := plan.Plan{Version: 1, Note: in.Note, NoteSHA256: in.NoteSHA256, Base: base, Entries: []plan.Entry{{
		Label: "E1", Kind: KindQuoted, Bases: map[string]string{"docs/example.md": "derived"},
		Edits: []plan.Edit{{Path: "docs/example.md", New: "Example"}},
	}}}
	var top map[string]any
	if err := json.Unmarshal([]byte(jsonText(p)), &top); err != nil {
		panic("planner: the example plan did not decode: " + err.Error())
	}
	delete(top, "Lane")
	for _, entry := range top["entries"].([]any) {
		delete(entry.(map[string]any), "After")
	}
	return jsonText(top)
}

// jsonText is v as one line of JSON, without the escaping of angle brackets and the ampersand, and with every rune that is not printable
// (a control byte, DEL, U+0085, a line or paragraph separator, a bidirectional mark, a no-break space) written as a u-escape of the JSON
// grammar: the text holds only printable text, no line break, and the example decodes to the task's own values (class C37).
func jsonText(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic("planner: the example plan did not encode: " + err.Error())
	}
	var out strings.Builder
	for _, r := range strings.TrimSuffix(b.String(), string(rune(10))) {
		if unicode.IsPrint(r) {
			out.WriteRune(r)
			continue
		}
		units := []rune{r}
		if r > 0xFFFF {
			high, low := utf16.EncodeRune(r)
			units = []rune{high, low}
		}
		for _, u := range units {
			out.WriteString(string(rune(92)) + "u" + fmt.Sprintf("%04x", u))
		}
	}
	return out.String()
}

// proseValue is a task value as the prose of the preamble shows it: as it is when it holds printable ASCII only, without a space, a
// double quote or a backslash (every ordinary note, plan id and commit), else Go-quoted, so that a line feed or a quote in a value
// never starts an instruction line or ends the value (class C37).
func proseValue(v string) string {
	for i := 0; i < len(v); i++ {
		if c := v[i]; c <= 32 || c >= 127 || c == 34 || c == 92 {
			return strconv.Quote(v)
		}
	}
	if v == "" {
		return strconv.Quote(v)
	}
	return v
}
