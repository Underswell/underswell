package toolchain

import "strings"

// rustKeyPath reads a key from the start of s, bare or quoted, with a dot between its parts (blanks around the dots are
// allowed) up to the equals sign; a quoted part is read with its escapes decoded; it gives the parts and the value after the equals sign, trimmed. ok is false for a
// line that is no key and value, such as a table header.
func rustKeyPath(s string) (parts []string, value string, ok bool) {
	for {
		s = strings.TrimLeft(s, rustBlank)
		part := ""
		switch {
		case s == "":
			return nil, "", false
		case s[:1] == dq || s[:1] == rustSq:
			text, rest, good := rustScanKey(s)
			if !good {
				return nil, "", false
			}
			part, s = text, rest
		default:
			n := 0
			for n < len(s) && strings.IndexByte(rustBare, s[n]) >= 0 {
				n++
			}
			if n == 0 {
				return nil, "", false
			}
			part, s = s[:n], s[n:]
		}
		parts = append(parts, part)
		s = strings.TrimLeft(s, rustBlank)
		switch {
		case strings.HasPrefix(s, "."):
			s = s[1:]
		case strings.HasPrefix(s, "="):
			return parts, strings.Trim(s[1:], rustBlank), true
		default:
			return nil, "", false
		}
	}
}
