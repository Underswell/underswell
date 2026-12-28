package tdd

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A failed run's test result keeps failure_excerpt, at most FailureExcerptBytes of plain text, each section at
// most failureSectionBytes; excerptCut marks left-out text.
const (
	FailureExcerptBytes = 8 << 10
	failureSectionBytes = 2 << 10
	excerptCut          = "[...]"
)

// excerptEscaped reports whether the excerpt writes r as an escape: a control character other than a line feed or a
// tab, or a format character (bidirectional controls, zero-width characters).
func excerptEscaped(r rune) bool {
	return r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r))
}

// escapeExcerpt is s as plain text: a carriage return before a line feed is dropped, a byte that is not UTF-8 and an
// escaped rune below U+0100 are written \xNN, any other escaped rune \uNNNN.
func escapeExcerpt(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == '\r' && strings.HasPrefix(s[i+1:], "\n"):
		case excerptEscaped(r) && r < 0x100:
			fmt.Fprintf(&b, `\x%02x`, r)
		case excerptEscaped(r):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteString(s[i : i+n])
		}
		i += n
	}
	return b.String()
}

// excerptHead is s within n bytes: its head, cut at a rune boundary and ended by a line excerptCut, when it is longer.
func excerptHead(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	k := n - len(excerptCut) - 1
	for k > 0 && !utf8.RuneStart(s[k]) {
		k--
	}
	return s[:k] + "\n" + excerptCut, true
}

// excerptTail is s within n bytes: its tail, cut at a rune boundary after a line excerptCut, when it is longer.
func excerptTail(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	k := len(s) - n + len(excerptCut) + 1
	for k < len(s) && !utf8.RuneStart(s[k]) {
		k++
	}
	return excerptCut + "\n" + s[k:], true
}

// checkExcerpt refuses a failure_excerpt over FailureExcerptBytes, not UTF-8, or holding a rune it writes as an escape.
func checkExcerpt(s string) error {
	switch {
	case len(s) > FailureExcerptBytes:
		return fmt.Errorf("the failure excerpt holds %d bytes, over %d", len(s), FailureExcerptBytes)
	case !utf8.ValidString(s):
		return errors.New("the failure excerpt is not UTF-8")
	case strings.IndexFunc(s, excerptEscaped) >= 0:
		return errors.New("the failure excerpt holds a control or format character")
	}
	return nil
}
