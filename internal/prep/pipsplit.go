package prep

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// breaks are the characters, besides the line feed, that Python's splitlines ends a line at: pip splits a file with it.
var breaks = string([]rune{11, 12, 13, 28, 29, 30, 0x85, 0x2028, 0x2029})

// back is the backslash that continues a line.
var back = string(rune(92))

// physicalLines splits data where Python's splitlines does (a carriage return and a line feed are one break), and gives
// the last piece too, empty when data ends with a break.
func physicalLines(data string) []string {
	var out []string
	start := 0
	for i := 0; i < len(data); {
		r, w := utf8.DecodeRuneInString(data[i:])
		switch {
		case r == 13 && i+1 < len(data) && data[i+1] == 10:
			out, i = append(out, data[start:i]), i+2
			start = i
		case r == 10 || strings.ContainsRune(breaks, r):
			out, i = append(out, data[start:i]), i+w
			start = i
		default:
			i += w
		}
	}
	return append(out, data[start:])
}

// pySpace is a character Python's str.strip and the regular expression class for white space take off.
func pySpace(r rune) bool { return unicode.IsSpace(r) || r >= 28 && r <= 31 }
