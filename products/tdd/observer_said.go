package tdd

import (
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// A vitest run without a result, in a tree that has test files: zero cases, or no report at all (Vitest 1 to 3 write
// none when they run no file). The driver's error says so and quotes the end of the runner's own output; the witness
// error gives that text.

// zeroCases is the driver's error of a run with no case at all.
const zeroCases = "zero cases in the whole run"

// noReport begins the driver's error of a vitest run whose report cannot be read.
const noReport = "cannot read the vitest report: "

// runnerSaid stands between the driver's error and the quoted output.
const runnerSaid = "; the test runner said: "

// trxUnread starts the driver's error of a TRX report it could not read; unreadBytes bounds it in a witness.
const trxUnread, unreadBytes = "cannot read the trx report: ", 1024

// observerNone is the reason of a driver's error as a witness says it.
func observerNone(output string) string {
	text := strings.TrimSpace(output)
	if strings.HasPrefix(text, trxUnread) {
		return noteHead(text, unreadBytes)
	}
	return text
}

// observerNoResult reports whether a driver's error text says why a run gave no result: it quotes the runner, or the
// run was refused for its snapshots.
func observerNoResult(text string) bool {
	return strings.HasPrefix(text, trxUnread) || strings.Contains(text, runnerSaid) || strings.Contains(text, snapshotsRefused) || strings.Contains(text, snapshotsUnknown) || strings.Contains(text, snapshotsUnrecorded)
}

// observerSaidBytes bounds the quoted end of the runner's output.
const observerSaidBytes = 600

// observerColours are the terminal colour sequences a runner writes under CI=1.
var observerColours = regexp.MustCompile(string(rune(27)) + "[[][0-9;]*m")

// observerTail keeps the last observerSaidBytes bytes written through it.
type observerTail struct {
	to   io.Writer
	last []byte
}

func (t *observerTail) Write(p []byte) (int, error) {
	t.last = append(t.last, p...)
	if n := len(t.last) - observerSaidBytes; n > 0 {
		t.last = t.last[n:]
	}
	return t.to.Write(p)
}

// observerSaid is the driver's error text with what the runner said: said is the end of the runner's output. Any other
// error, another format or a tree without test files keeps its text.
func observerSaid(format, text string, tree []string, said []byte) string {
	isTest := func(p string) bool { return strings.Contains(p, ".test.") || strings.Contains(p, ".spec.") }
	if format != "vitest" || !slices.ContainsFunc(tree, isTest) || text != zeroCases && !strings.HasPrefix(text, noReport) {
		return text
	}
	if text == zeroCases {
		text += " although the tree has test files"
	}
	plain := observerColours.ReplaceAllString(strings.ToValidUTF8(string(said), ""), "")
	words := strings.Join(strings.FieldsFunc(plain, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if words == "" {
		words = "nothing"
	}
	return text + runnerSaid + words
}
