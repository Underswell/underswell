package tdd

import (
	"strconv"
	"strings"
)

// jvmScan walks a Java or Kotlin source and keeps its identifiers, punctuation marks and literals. Comments and string
// and character literals hold no declaration; Kotlin's comments nest and its strings hold code in templates. What it cannot
// read with certainty ends the scan with the reason in problem.
type jvmScan struct {
	s       []rune
	i, nest int
	kotlin  bool
	out     []string
	problem string
}

// fail ends the scan; the first reason stays.
func (sc *jvmScan) fail(reason string) {
	if sc.problem == "" {
		sc.problem = reason
	}
	sc.i = len(sc.s)
}

// at reports whether the source holds want at the scan's place.
func (sc *jvmScan) at(want string) bool {
	for k, r := range []rune(want) {
		if sc.i+k >= len(sc.s) || sc.s[sc.i+k] != r {
			return false
		}
	}
	return true
}

// ends reports whether the source has a line break at place i.
func (sc *jvmScan) ends(i int) bool {
	return i < len(sc.s) && (sc.s[i] == 10 || sc.s[i] == 13)
}

// javaEscapes refuses a Java unicode escape that the compiler would read as a line break, a quote, a backslash or a
// part of a comment mark, since the scan does not expand escapes.
func (sc *jvmScan) javaEscapes() {
	shaping, slashes := string([]rune{10, 13, 34, 39, 42, 47, 92}), 0
	for i := 0; i < len(sc.s); i++ {
		if sc.s[i] == 92 {
			slashes++
			continue
		}
		if sc.s[i] == 'u' && slashes%2 == 1 {
			j := i
			for j < len(sc.s) && sc.s[j] == 'u' {
				j++
			}
			v, err := strconv.ParseUint(string(sc.s[j:min(j+4, len(sc.s))]), 16, 32)
			if err != nil || j+4 > len(sc.s) || strings.ContainsRune(shaping, rune(v)) {
				sc.fail("a unicode escape that changes how the source reads")
				return
			}
		}
		slashes = 0
	}
}
