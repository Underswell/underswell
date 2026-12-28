package installcli

import (
	"fmt"
	"strings"
)

// inspectPresence reads the Result of an inspection of an image or a volume (kind says which): it is
// present on exit 0 and absent ONLY when the daemon exits 1 and says, on every line it wrote, that it has no
// such image or no such volume (the kind inspected, its own words, whatever the case). Any other non-zero
// exit is an error that carries the daemon's last line: what the daemon did not say is never read as absence.
func inspectPresence(kind, name string, res Result) (bool, error) {
	if res.Exit == 0 {
		return true, nil
	}
	if res.Exit == 1 && saysAbsent(kind, res.Stderr) {
		return false, nil
	}
	return false, fmt.Errorf("docker %s inspect %s exited %d: %s", kind, name, res.Exit, lastLine(res.Stderr))
}

// saysAbsent is true when stderr holds at least one line and every line is the daemon's absence words for kind.
func saysAbsent(kind, stderr string) bool {
	said := 0
	for _, line := range strings.Split(stderr, newline) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !absenceLine(kind, line) {
			return false
		}
		said++
	}
	return said > 0
}

// absenceLine is true when line, in any case, is the daemon's own words for an image or a volume it does not hold:
// an optional "Error response from daemon: " or "Error: ", then "no such <kind>" alone or followed by ": <name>" (a
// volume's also as "get <name>: no such <kind>"); anything else on the line, before or after, is not absence.
func absenceLine(kind, line string) bool {
	l := strings.ToLower(strings.TrimSpace(line))
	for _, prefix := range []string{"error response from daemon: ", "error: "} {
		if rest, ok := strings.CutPrefix(l, prefix); ok {
			l = rest
			break
		}
	}
	words := "no such " + kind
	if name, ok := strings.CutPrefix(l, "get "); ok && kind == "volume" {
		held, said, found := strings.Cut(name, ": ")
		return found && oneWord(held) && said == words
	}
	name, ok := strings.CutPrefix(l, words+": ")
	return l == words || ok && oneWord(name)
}

// oneWord is true when text is one name: not empty, no space in it.
func oneWord(text string) bool { return len(strings.Fields(text)) == 1 && !strings.Contains(text, " ") }
