package runner

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// shortLine reports one short printable line: at most 200 bytes, no space at either end and no character that is not a
// printable one (letters, marks, numbers, punctuation, symbols and the ASCII space), so no control, tab, line or
// paragraph separator, no other kind of space and no format character. The replacement character U+FFFD is refused
// too: the JSON decoder reads a byte that is not UTF-8, and a lone surrogate escape, inside the reason as it.
func shortLine(s string) bool {
	return len(s) <= 200 && !strings.HasPrefix(s, " ") && !strings.HasSuffix(s, " ") &&
		!strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) || r == utf8.RuneError })
}
