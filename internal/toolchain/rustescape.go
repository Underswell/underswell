package toolchain

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// rustEscape reads the TOML escape at s[i], a backslash: the text it stands for and its length; ok is false if undefined.
func rustEscape(s string, i int) (text string, n int, ok bool) {
	if i+1 >= len(s) {
		return "", 0, false
	}
	if r, found := rustSimple(s[i+1]); found {
		return r, 2, true
	}
	digits := map[byte]int{'x': 2, 'u': 4, 'U': 8}[s[i+1]]
	if digits == 0 || i+2+digits > len(s) {
		return "", 0, false
	}
	code, err := strconv.ParseUint(s[i+2:i+2+digits], 16, 32)
	if err != nil || !utf8.ValidRune(rune(code)) {
		return "", 0, false
	}
	return string(rune(code)), 2 + digits, true
}

// rustSimple gives what a one-letter escape of a TOML basic string stands for: b t n f r e, the quote and the backslash.
func rustSimple(c byte) (string, bool) {
	if i := strings.IndexByte("btnfre", c); i >= 0 {
		return string([]byte{8, 9, 10, 12, 13, 27}[i : i+1]), true
	}
	return string(rune(c)), c == dq[0] || c == rustBs[0]
}

// rustLoose gives the text with every valid escape replaced by what it stands for (an invalid one stays as written).
func rustLoose(s string) string {
	if !strings.Contains(s, rustBs) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == rustBs[0] {
			if t, n, ok := rustEscape(s, i); ok {
				b.WriteString(t)
				i += n
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// rustScanKey reads a quoted key at the start of v, a literal one as written and a basic one with its escapes decoded:
// the key and what follows the closing quote; ok is false for anything that is no one-line string.
func rustScanKey(v string) (key, rest string, ok bool) {
	if v == "" || v[:1] != dq && v[:1] != rustSq {
		return "", "", false
	}
	if v[:1] == rustSq {
		end := strings.Index(v[1:], rustSq)
		if end < 0 {
			return "", "", false
		}
		return v[1 : end+1], v[end+2:], true
	}
	var b strings.Builder
	for i := 1; i < len(v); {
		switch {
		case v[i] == dq[0]:
			return b.String(), v[i+1:], true
		case v[i] == rustBs[0]:
			t, n, good := rustEscape(v, i)
			if !good {
				return "", "", false
			}
			b.WriteString(t)
			i += n
		default:
			b.WriteByte(v[i])
			i++
		}
	}
	return "", "", false
}
