package tdd

import (
	"errors"
	"strings"
	"unicode/utf8"

	"underswell/internal/product"
)

// An Analyst phase whose stream proves no Red witness is explained by its commit's change. The engine reads the change
// before the teardown, records the note as the commit-change entry and names it in the reason: each BLOCKED line
// ("analyst blocked: <path>: <line>"), the changed paths ("analyst changed: <paths>"), why the change was not read
// whole, and "required test absent" when the test is absent from the stream. At most product.NoteBytes of plain text on
// one line: escaped as the failure excerpt, line feed and tab too; the body is cut with a [...] mark so that the end
// stays.

// noteCut marks where a text of the note was cut; noteProblemBytes bounds why the change was not read whole.
const (
	noteCut          = " [...]"
	noteProblemBytes = 128
)

var noteEscapes = strings.NewReplacer(string(rune(10)), string(rune(92))+"x0a", string(rune(9)), string(rune(92))+"x09")

// explainFor is the Explain of the observation read from the tool's stream.
func explainFor(tool string, as forms, f product.ObservationFacts) (func(product.Change) string, bool) {
	if f.Step < 1 || f.Step > len(phases) || phases[f.Step-1] != Analyst {
		return nil, false
	}
	rec, err := product.One(f.Records, KindPhaseInput, SubjectPhaseInput)
	if err != nil {
		return nil, false
	}
	input, err := as.input(rec.Payload)
	if err != nil {
		return nil, false
	}
	stream, err := observerStreamFor(tool, f.Runs)
	if err != nil {
		return nil, false
	}
	if _, err = Witness(stream, input.RequiredTest); err == nil {
		return nil, false
	}
	var missing testAbsent
	absent := errors.As(err, &missing) && missing.none == ""
	return func(c product.Change) string { return blockedNote(c, absent) }, true
}

// blockedNote is the note on the change.
func blockedNote(c product.Change, absent bool) string {
	var body []string
	for _, b := range c.Blocked {
		body = append(body, "analyst blocked: "+noteText(b.Path)+": "+noteText(b.Line))
	}
	paths := make([]string, len(c.Paths))
	for i, p := range c.Paths {
		paths[i] = noteText(p)
	}
	if len(paths) == 0 {
		paths = []string{"no path"}
	}
	body = append(body, "analyst changed: "+strings.Join(paths, ", "))
	tail := ""
	if c.Problem != "" {
		tail += "; " + noteHead(noteText(c.Problem), noteProblemBytes)
	}
	if absent {
		tail += "; required test absent"
	}
	return noteHead(strings.Join(body, "; "), product.NoteBytes-len(tail)) + tail
}

// noteText is s as plain text on one line.
func noteText(s string) string { return noteEscapes.Replace(escapeExcerpt(s)) }

// noteHead is s within n bytes: its head, cut at a rune boundary and marked, when it is longer.
func noteHead(s string, n int) string {
	if len(s) <= n {
		return s
	}
	k := max(n-len(noteCut), 0)
	for k > 0 && !utf8.RuneStart(s[k]) {
		k--
	}
	return s[:k] + noteCut
}
