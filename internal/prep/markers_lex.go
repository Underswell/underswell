package prep

import (
	"errors"
	"strings"
)

// The bytes the markers are read by: a tab, an apostrophe and a quote.
const (
	mTab   = 9
	mApos  = 39
	mQuote = 34
)

// A token is a word (a variable or and, or, not, in), a quoted string, an operator or a parenthesis.
type markerTok struct {
	kind byte // w word, s string, o operator, ( or )
	s    string
}

func markerTokens(m string) ([]markerTok, error) {
	var out []markerTok
	for i := 0; i < len(m); {
		c := m[i]
		switch {
		case c == ' ' || c == mTab:
			i++
		case c == '(' || c == ')':
			out, i = append(out, markerTok{c, string(c)}), i+1
		case c == mApos || c == mQuote:
			j := strings.IndexByte(m[i+1:], c)
			if j < 0 {
				return nil, errors.New("the marker has a string that does not end")
			}
			out, i = append(out, markerTok{'s', m[i+1 : i+1+j]}), i+j+2
		case strings.IndexByte("<>=!~", c) >= 0:
			j := i
			for j < len(m) && strings.IndexByte("<>=!~", m[j]) >= 0 {
				j++
			}
			out, i = append(out, markerTok{'o', m[i:j]}), j
		case c == '_' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9':
			j := i
			for j < len(m) && (m[j] == '_' || m[j] == '.' || m[j] >= 'a' && m[j] <= 'z' || m[j] >= 'A' && m[j] <= 'Z' || m[j] >= '0' && m[j] <= '9') {
				j++
			}
			out, i = append(out, markerTok{'w', m[i:j]}), j
		default:
			return nil, errors.New("the marker has a character " + quoted(string(c)) + " it does not know")
		}
	}
	return out, nil
}
