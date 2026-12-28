package tdd

import (
	"strings"
	"unicode"
)

// Java also takes currency signs and connectors.
func jvmStarts(r rune, kotlin bool) bool {
	return r == '_' || unicode.IsLetter(r) || !kotlin && unicode.In(r, unicode.Nl, unicode.Sc, unicode.Pc)
}

// Java also takes combining marks.
func jvmPart(r rune, kotlin bool) bool {
	return jvmStarts(r, kotlin) || unicode.IsDigit(r) || !kotlin && unicode.In(r, unicode.Mn, unicode.Mc)
}

// word reads a whole identifier or number.
func (sc *jvmScan) word() string {
	start := sc.i
	for sc.i < len(sc.s) && jvmPart(sc.s[sc.i], sc.kotlin) {
		sc.i++
	}
	return string(sc.s[start:sc.i])
}

// quoted reads a whole Kotlin quoted name; the token keeps one mark, so it is no keyword.
func (sc *jvmScan) quoted() string {
	mark := sc.s[sc.i]
	sc.i++
	start, barred := sc.i, ".;[]/<>:"+string([]rune{10, 13, 92})
	for sc.i < len(sc.s) && sc.s[sc.i] != mark {
		if strings.ContainsRune(barred, sc.s[sc.i]) {
			sc.fail("a quoted name that the JVM does not allow")
			return ""
		}
		sc.i++
	}
	if sc.i >= len(sc.s) || sc.i == start {
		sc.fail("an unterminated or empty quoted name")
		return ""
	}
	sc.i++
	return string(sc.s[start-1 : sc.i-1])
}
