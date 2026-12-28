package tdd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// erroredPrefix starts the package output line a profile's stream writes for a case that errored (profileReasons), and
// erroredAction is the action of the event that repeats it, which no text of a report or a tool can set.
const (
	erroredPrefix = "errored case "
	erroredAction = "errored-case"
)

// erroredNoteBytes bounds the first message line an errored required test adds to its reason.
const erroredNoteBytes = 300

// testErrored is the witness error of a required test that the report holds as errored, itself or by a case name of it:
// its file then carries no test, so without this the reason would say the test is absent.
type testErrored struct{ test, name, first string }

func (e testErrored) Error() string {
	if e.name != e.test {
		return fmt.Sprintf("no Red witness: test %s is no Red: the report holds its case %s as errored: %s", e.test, e.name, e.first)
	}
	return fmt.Sprintf("no Red witness: test %s is in the report but errored, so it is no Red: %s", e.test, e.first)
}

// recordedParameters is the title, decoded, of the first method in the stream that is the one test names but has
// parameters, in a Java or Kotlin file; else "". An errored case's title stands only in its note.
func recordedParameters(stream []byte, test string) string {
	for _, line := range bytes.Split(stream, []byte(profileNL)) {
		var ev event
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		title := ev.Test
		if ev.Action == erroredAction {
			title, _, _ = strings.Cut(strings.TrimPrefix(ev.Output, erroredPrefix), ": ")
		}
		want, ok := strings.CutPrefix(test, ev.Package+".")
		jvm := strings.HasSuffix(ev.Package, ".java") || strings.HasSuffix(ev.Package, ".kt")
		if ok && jvm && strings.HasPrefix(title, want+"%28") {
			if plain, err := url.PathUnescape(title); err == nil {
				return plain
			}
			return title
		}
	}
	return ""
}

// erroredCase finds test, or else a case of it, among the errored lines of its package and gives its name and first
// message line.
func erroredCase(lines map[string][]string, test string) (name, first string, found bool) {
	for pkg, list := range lines {
		want, ok := strings.CutPrefix(test, pkg+".")
		if !ok {
			continue
		}
		for _, line := range list {
			got, message, _ := strings.Cut(strings.TrimPrefix(strings.TrimRight(line, profileNL), erroredPrefix), ": ")
			if got != want && (found || !strings.HasPrefix(got, want+"/")) {
				continue
			}
			name, first, found = pkg+"."+noteText(got), noteHead(noteText(message), erroredNoteBytes), true
			if got == want {
				return name, first, true
			}
		}
	}
	return name, first, found
}
