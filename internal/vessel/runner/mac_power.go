package runner

import (
	"regexp"
	"strings"
)

var decimalRE = regexp.MustCompile("^[0-9]+$")

// powerValues reads sleep and autorestart from pmset -g. Each must appear exactly once as a whole setting record: the
// key, a value of decimal digits and nothing else but at most one note in brackets (pmset writes "sleep 0 (sleep
// prevented by ...)"): no text before, between or after notes. A record of either key that is incomplete or has any
// other form makes the answer unknown (ok is false); it is never skipped. Other keys, among them disksleep and
// autorestartatconnect, are not read.
func powerValues(out []byte) (sleep, autorestart string, ok bool) {
	var seenSleep, seenRestart int
	bad := false
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != "sleep" && f[0] != "autorestart" {
			continue
		}
		if len(f) < 2 {
			bad = true
			continue
		}
		note := strings.Join(f[2:], " ")
		if !decimalRE.MatchString(f[1]) || note != "" && !oneNote(note) {
			bad = true
			continue
		}
		if f[0] == "sleep" {
			sleep, seenSleep = f[1], seenSleep+1
		} else {
			autorestart, seenRestart = f[1], seenRestart+1
		}
	}
	return sleep, autorestart, !bad && seenSleep == 1 && seenRestart == 1
}

// oneNote reports one bracketed note: it opens with "(", the bracket that closes it is the last character (so no text
// stands between two notes and none follows the note) and the brackets inside it are balanced.
func oneNote(s string) bool {
	depth := 0
	for i, r := range s {
		if r == '(' {
			depth++
		} else if r == ')' {
			depth--
		}
		if depth == 0 && i < len(s)-1 {
			return false
		}
	}
	return s[0] == '(' && depth == 0
}
