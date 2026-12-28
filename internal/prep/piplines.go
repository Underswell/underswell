package prep

import (
	"strings"
	"unicode/utf8"
)

// A logicalLine is a line of a requirements file as pip reads it: the physical lines it was joined from, and its text with
// the continuations joined, the comment cut off and both ends trimmed.
type logicalLine struct {
	Text string
	Raw  []string
}

// pipLines joins and cleans the lines of a requirements file as pip does (join_lines, ignore_comments): a line that
// ends with a backslash goes on with the next one, joined with nothing between them; a comment line never continues;
// a comment starts at a number sign that begins the line or follows white space. Empty lines are kept, with an empty text.
func pipLines(data string) []logicalLine {
	var out []logicalLine
	var parts, raws []string
	for _, l := range physicalLines(data) {
		raws = append(raws, l)
		comment := strings.HasPrefix(strings.TrimLeftFunc(l, pySpace), "#")
		if strings.HasSuffix(l, back) && !comment {
			parts = append(parts, strings.Trim(l, back))
			continue
		}
		if comment {
			l = " " + l
		}
		out = append(out, logicalLine{cutComment(strings.Join(append(parts, l), "")), raws})
		parts, raws = nil, nil
	}
	return out
}

// cutComment is a joined line without its comment, trimmed.
func cutComment(l string) string {
	for i := 0; i < len(l); i++ {
		if r, _ := utf8.DecodeLastRuneInString(l[:i]); l[i] == '#' && (i == 0 || pySpace(r)) {
			return strings.TrimFunc(l[:i], pySpace)
		}
	}
	return strings.TrimFunc(l, pySpace)
}

// splitOptions is a logical line as pip splits it (break_args_options): the requirement before the first word, between
// spaces, that starts with a dash, and the options from that word on.
func splitOptions(text string) (args, opts string) {
	words := strings.Split(text, " ")
	for i, w := range words {
		if strings.HasPrefix(w, "-") {
			return strings.TrimSpace(strings.Join(words[:i], " ")), strings.Join(words[i:], " ")
		}
	}
	return strings.TrimSpace(text), ""
}
