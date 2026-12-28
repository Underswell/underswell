package prep

import (
	"regexp"
	"strconv"
	"strings"
)

// quotedMax bounds, in bytes, each text of a lock that a notice or a refusal carries.
const quotedMax = 80

// quoted is a name, a version or a marker of a lock as a notice or a refusal carries it: the lock is untrusted text,
// so it is cut to quotedMax bytes and quoted.
func quoted(s string) string {
	if len(s) > quotedMax {
		s = s[:quotedMax] + "..."
	}
	return strconv.Quote(s)
}

// quotedAll is the texts of l, each quoted.
func quotedAll(l []string) string {
	out := make([]string, len(l))
	for i, s := range l {
		out[i] = quoted(s)
	}
	return strings.Join(out, ", ")
}

// versionForm is the character set of a PEP 440 version and a bound of its length.
var versionForm = regexp.MustCompile("^[0-9A-Za-z._+!-]{1,64}$")

// lockError is a refusal of a Python lock's conversion. Its text holds the lock's own, so its type names its
// diagnostic class (Diagnose) and no mark of a class is looked for in it.
type lockError struct{ text string }

func (e *lockError) Error() string { return e.text }
