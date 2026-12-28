// Package redact removes what looks like a credential from text that is about to be stored (the failed attempt's patch
// passes through it before the ledger keeps it). It is a filter by shape, not a proof: a secret that has none of the
// shapes below, or that an agent encoded, passes through.
package redact

import (
	"regexp"
	"strings"
)

// Mark replaces every value the rules remove.
const Mark = "[REDACTED]"

// rule is one shape and what replaces a match (the name of an assignment stays, its value goes).
type rule struct {
	re   *regexp.Regexp
	repl string
}

// rx compiles a pattern written with ~ for a backslash and # for a double quote, so that the source holds neither.
func rx(pattern string) *regexp.Regexp {
	return regexp.MustCompile(strings.NewReplacer("~", string(rune(92)), "#", string(rune(34))).Replace(pattern))
}

var rules = []rule{
	// A private key block, to its end line, or to the end of the text when the end was cut.
	{rx("(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY-----|~z)"), Mark},
	// Tokens with a fixed prefix: provider keys, GitHub, AWS, Slack, Google, a JSON web token.
	{rx("~b(?:sk-[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|(?:AKIA|ASIA)[0-9A-Z]{16}|xox[abprs]-[A-Za-z0-9-]{10,}|AIza[0-9A-Za-z_-]{35}|eyJ[A-Za-z0-9_-]{8,}~.[A-Za-z0-9_-]{8,}~.[A-Za-z0-9_-]{8,})"), Mark},
	// A bearer or basic credential in a header.
	{rx("(?i)~b(bearer|basic)[ ~t]+[A-Za-z0-9._+/=-]{16,}"), "${1} " + Mark},
	// The password of a URL.
	{rx("(://[^~s:/@#']+:)[^~s/@#']+@"), "${1}" + Mark + "@"},
	// A name that says it holds a secret, then : or =, then a value (quoted or not): the name stays.
	{rx("(?i)(~b[~w.-]*(?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|credential|auth)[~w.-]*[#']?[ ~t]*[:=][ ~t]*)(#[^#~n]{4,}#|'[^'~n]{4,}'|[^~s#',;]{4,})"), "${1}" + Mark},
}

// Text returns s with every match of the rules replaced, and how many replacements it made.
func Text(s string) (string, int) {
	n := 0
	for _, r := range rules {
		s = r.re.ReplaceAllStringFunc(s, func(m string) string {
			n++
			return r.re.ReplaceAllString(m, r.repl)
		})
	}
	return s, n
}
