package planner

import (
	"encoding/json"
	"strings"

	"underswell/products/tdd"
)

// quotedProbePaths are the expected-file paths each profile's lander input is offered. A language is named when some probe
// is taken.
var quotedProbePaths = []string{"example.txt"}

// openLanguages are the languages an open-tdd entry's input names: the language of each profile tdd.DecodeAnyInput selects among.
func openLanguages() string {
	var names []string
	for _, p := range tdd.Profiles() {
		names = append(names, p.Language)
	}
	return orList(names)
}

// quotedLanguages are the languages a quoted entry's input names: those of the profiles whose lander input tdd.DecodeQuotedInput takes,
// found by offering it one input for each profile's language and each probe path.
func quotedLanguages() string {
	var names []string
	for _, p := range tdd.Profiles() {
		for _, path := range quotedProbePaths {
			raw, err := json.Marshal(map[string]any{"version": 1, "expected_files": map[string]string{path: "absent"}, "language": p.Language})
			if err != nil {
				panic("planner: the language probe did not encode: " + err.Error())
			}
			if _, language, err := tdd.DecodeQuotedInput(raw); err == nil && language == p.Language {
				names = append(names, p.Language)
				break
			}
		}
	}
	return orList(names)
}

// orList is names written as a, b or c.
func orList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}
