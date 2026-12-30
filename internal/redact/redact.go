// Package redact removes what looks like a credential from text that is about to be stored (the failed attempt's patch
// passes through it before the ledger keeps it). It is a filter by shape, not a proof: a secret that has none of the
// shapes below, or that an agent encoded, passes through.
package redact

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Mark replaces every value the rules remove.
const Mark = "[REDACTED]"

// rule is one shape. What a match loses is the whole of it, or else what follows its first group (the word or the
// name before the value stays); of the password of a URL the "@" stays too.
type rule struct {
	re    *regexp.Regexp
	after bool // the first group stays
	keep  int  // bytes at the end of a match that stay
}

// rx compiles a pattern written with ~ for a backslash and # for a double quote, so that the source holds neither.
func rx(pattern string) *regexp.Regexp {
	return regexp.MustCompile(strings.NewReplacer("~", string(rune(92)), "#", string(rune(34))).Replace(pattern))
}

var rules = []rule{
	// A private key block, to its end line, or to the end of the text when the end was cut.
	{rx("(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY-----|~z)"), false, 0},
	// Tokens with a fixed prefix: provider keys, GitHub, AWS, Slack, Google, a JSON web token.
	{rx("~b(?:sk-[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|(?:AKIA|ASIA)[0-9A-Z]{16}|xox[abprs]-[A-Za-z0-9-]{10,}|AIza[0-9A-Za-z_-]{35}|eyJ[A-Za-z0-9_-]{8,}~.[A-Za-z0-9_-]{8,}~.[A-Za-z0-9_-]{8,})"), false, 0},
	// A bearer or basic credential in a header.
	{rx("(?i)~b((?:bearer|basic)[ ~t]+)[A-Za-z0-9._+/=-]{16,}"), true, 0},
	// The password of a URL.
	{rx("(://[^~s:/@#']+:)[^~s/@#']+@"), true, 1},
	// A name that says it holds a secret, then : or =, then a value (quoted or not): the name stays. "::" is no
	// assignment, as in Auth::login: a value that follows ":" at once does not begin with one.
	{rx(named + "(?:=[ ~t]*|:[ ~t]+))(" + quoted + "|[^~s#',;]{4,})"), true, 0},
	{rx(named + ":)(" + quoted + "|[^~s#',;:][^~s#',;]{3,})"), true, 0},
}

// named is such a name, up to its mark; quoted is a value between marks.
const (
	named  = "(?i)(~b[~w.-]*(?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|credential|auth)[~w.-]*[#']?[ ~t]*"
	quoted = "#[^#~n]{4,}#|'[^'~n]{4,}'"
)

// tail is how many bytes at the end of s are a name, maybe with its mark: there the next assignment of one rule may
// begin, inside what the last one took as its value, as in "auth: password=x".
func tail(s string) int {
	part := strings.TrimRight(s, ":=")
	part = strings.TrimRightFunc(part, func(r rune) bool {
		return r == '.' || r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
	})
	return len(s) - len(part)
}

// Text returns s with every match of the rules replaced, and how many replacements it made. All rules read s as it
// is, and what they find is taken out together: matches that overlap are one replacement.
func Text(s string) (string, int) {
	var spans [][2]int
	for _, r := range rules {
		if !r.after {
			for _, m := range r.re.FindAllStringSubmatchIndex(s, -1) {
				spans = append(spans, [2]int{m[0], m[1] - r.keep})
			}
			continue
		}
		// What follows a name may itself hold the next name, so the search goes on inside what was taken.
		first := len(spans)
		for at := 0; at < len(s); {
			m := r.re.FindStringSubmatchIndex(s[at:])
			if m == nil {
				break
			}
			from, to := at+m[3], at+m[1]-r.keep
			if n := len(spans); n > first && from <= spans[n-1][1] {
				spans[n-1][1] = max(spans[n-1][1], to)
			} else {
				spans = append(spans, [2]int{from, to})
			}
			at = max(from, at+m[1]-tail(s[at:at+m[1]]))
		}
	}
	if len(spans) == 0 {
		return s, 0
	}
	slices.SortFunc(spans, func(a, b [2]int) int { return cmp.Compare(a[0], b[0]) })
	var out strings.Builder
	n, done := 0, 0
	for _, x := range spans {
		if n == 0 || x[0] >= done {
			out.WriteString(s[done:x[0]])
			out.WriteString(Mark)
			n++
		}
		done = max(done, x[1])
	}
	out.WriteString(s[done:])
	return out.String(), n
}
