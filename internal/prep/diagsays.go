package prep

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// The bounds of a quote: lines and bytes. The Maven form keeps the last lines, the others the first.
const (
	quoteLines = 12
	lineBytes  = 300
	quoteBytes = 2000
)

// mavenHelp starts the lines of a failed Maven run that are help, not the failure.
var mavenHelp = []string{"To see the full stack trace", "Re-run Maven", "For more information", "[Help ", "After correcting the problems", "mvn <args>"}

// gradleSays gives the Where and What went wrong blocks after the last FAILURE line; nothing when they hold only headings.
func gradleSays(lines []string) []string {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "FAILURE: ") {
			lines = lines[i:]
			break
		}
	}
	var said []string
	in, body := false, false
	for _, l := range lines {
		head := l == "* Where:" || l == "* What went wrong:"
		if head {
			in = true
		} else if strings.HasPrefix(l, "* ") || strings.HasPrefix(l, "====") || strings.HasPrefix(l, "BUILD FAILED") {
			in = false
		}
		if in && strings.TrimSpace(l) != "" && len(said) < quoteLines {
			said, body = append(said, l), body || !head
		}
	}
	if !body {
		return nil
	}
	return said
}

// mavenSays gives the last 12 distinct ERROR and FATAL lines that are not help, without their level, each at the place
// of its last occurrence.
func mavenSays(lines []string) []string {
	var said []string
	seen := map[string]bool{}
	for i := len(lines) - 1; i >= 0 && len(said) < quoteLines; i-- {
		rest, isError := strings.CutPrefix(lines[i], "[ERROR]")
		if !isError {
			if rest, isError = strings.CutPrefix(lines[i], "[FATAL]"); !isError {
				continue
			}
		}
		rest = strings.TrimPrefix(strings.TrimPrefix(rest, " "), "[ERROR] ")
		rest, _, _ = strings.Cut(rest, "-> [Help ")
		rest = strings.TrimRight(rest, " ")
		if rest == "" || seen[rest] || slices.ContainsFunc(mavenHelp, func(h string) bool { return strings.HasPrefix(rest, h) }) {
			continue
		}
		seen[rest] = true
		said = append(said, rest)
	}
	slices.Reverse(said)
	return said
}

// dotnetSays gives the first 12 distinct lines that hold a dotnet error.
func dotnetSays(lines []string) []string {
	var said []string
	seen := map[string]bool{}
	for _, l := range lines {
		if len(said) < quoteLines && strings.Contains(l, ": error ") && !seen[l] {
			seen[l] = true
			said = append(said, l)
		}
	}
	return said
}

// cutAt cuts s to at most n bytes at a rune border, marked with "...".
func cutAt(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := n - 3
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i] + "..."
}
