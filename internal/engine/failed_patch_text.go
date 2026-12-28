package engine

import (
	"strings"
	"unicode/utf8"

	"underswell/internal/redact"
)

// boundedPatch is the diff text, redacted, as plain UTF-8 and cut to PatchBytes (marker included) at a line end; cut says
// the text was already cut by the read. The redaction comes first, so a cut never leaves half of a secret that it would have caught.
func boundedPatch(diff string, cut bool) (string, bool) {
	text, _ := redact.Text(plain(diff))
	if len(text) <= PatchBytes && !cut {
		return text, false
	}
	keep := PatchBytes - len(PatchCutMarker) - 1
	if len(text) > keep {
		text = text[:keep]
		for !utf8.ValidString(text[max(0, len(text)-utf8.UTFMax):]) {
			text = text[:len(text)-1]
		}
	}
	if i := strings.LastIndex(text, newline); i >= 0 {
		text = text[:i+1]
	}
	return text + PatchCutMarker + newline, true
}

// replacement stands for a byte that is not UTF-8 and for NUL.
const replacement = string(rune(0xfffd))

// plain is s as valid UTF-8 text with no NUL (which jsonb refuses).
func plain(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, replacement), nul, replacement)
}
