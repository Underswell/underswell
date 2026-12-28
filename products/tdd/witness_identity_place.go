package tdd

import (
	"regexp"
	"strings"
)

// standing returns whether the captured text[from:to] is an identity where it stands. from must not fall between calls.
// A Python address counts only inside a representation still open on its line, whatever follows it. A JVM hash is not
// one before a dot or a hyphen: that is an e-mail address or a longer name.
func standing(form *regexp.Regexp, text string) func(from, to int) bool {
	at, depth := 0, 0
	return func(from, to int) bool {
		if form == jvmIdentity && text[from-1] == '@' {
			return to == len(text) || (text[to] != '.' && text[to] != '-')
		}
		if form != pythonIdentity || !strings.HasSuffix(text[:from], " at 0x") {
			return true
		}
		for ; at < from; at++ {
			switch {
			case text[at] == profileNL[0]:
				depth = 0
			case text[at] == '<' && startsName(text[at+1:]):
				depth++
			case text[at] == '>' && depth > 0:
				depth--
			}
		}
		return depth > 0
	}
}

// startsName reports whether s starts as the name after the '<' of a representation does, unlike "a < b" or "<=".
func startsName(s string) bool {
	return s != "" && (s[0] == '_' || 'a' <= s[0]|32 && s[0]|32 <= 'z')
}
