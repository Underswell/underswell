package toolchain

import "strings"

// rustPair is one key and value of an inline table; str says that the value is a string.
type rustPair struct {
	key []string
	val string
	str bool
}

// rustInline reads the one-line inline table at the start of v: pairs whose value is a string, a bare word or an array
// of strings (which is skipped), and only a comment after the closing brace. ok is false for anything else, such as
// a table inside it or a table that does not close on the line.
func rustInline(v string) (pairs []rustPair, ok bool) {
	if !strings.HasPrefix(v, "{") {
		return nil, false
	}
	s := strings.TrimLeft(v[1:], rustBlank)
	for s != "" {
		if s[:1] == "}" {
			tail := strings.Trim(s[1:], rustBlank)
			return pairs, tail == "" || tail[:1] == "#"
		}
		key, rest, good := rustKeyPath(s)
		if !good || rest == "" {
			return nil, false
		}
		p := rustPair{key: key}
		switch {
		case rest[:1] == dq || rest[:1] == rustSq:
			text, tail, isStr := rustScan(rest)
			if !isStr {
				return nil, false
			}
			p.val, p.str, rest = text, true, tail
		case rest[:1] == "[":
			tail, closed := rustSkipArray(rest[1:])
			if !closed {
				return nil, false
			}
			rest = tail
		default:
			n := 0
			for n < len(rest) && strings.IndexByte(rustValue, rest[n]) >= 0 {
				n++
			}
			if n == 0 {
				return nil, false
			}
			p.val, rest = rest[:n], rest[n:]
		}
		pairs = append(pairs, p)
		rest = strings.TrimLeft(rest, rustBlank)
		if strings.HasPrefix(rest, ",") {
			rest = strings.TrimLeft(rest[1:], rustBlank)
		} else if !strings.HasPrefix(rest, "}") {
			return nil, false
		}
		s = rest
	}
	return nil, false
}

// rustSkipArray steps over the strings of an array on one line, after its opening bracket: it gives what follows the
// closing bracket. closed is false for anything but strings and commas.
func rustSkipArray(s string) (rest string, closed bool) {
	need := false
	for s = strings.TrimLeft(s, rustBlank); s != ""; s = strings.TrimLeft(s, rustBlank) {
		if s[:1] == "]" {
			return s[1:], true
		}
		if need {
			return "", false
		}
		_, tail, ok := rustScan(s)
		if !ok {
			return "", false
		}
		s = strings.TrimLeft(tail, rustBlank)
		if strings.HasPrefix(s, ",") {
			s = s[1:]
		} else {
			need = true
		}
	}
	return "", false
}
