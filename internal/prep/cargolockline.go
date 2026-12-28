package prep

import (
	"regexp"
	"strings"
)

// lockNumber is a decimal integer or float of TOML, with underscores between digits and no leading zero in the integer part.
var lockNumber = regexp.MustCompile("^[+-]?(0|[1-9][0-9]*(_[0-9]+)*)([.][0-9]+(_[0-9]+)*)?([eE][+-]?[0-9]+(_[0-9]+)*)?$")

// lockItem is one line of a Cargo.lock as the reader takes it: a table header, or a key with its string value, or
// another key; open says that an array of strings goes on in the next lines, and noComma that its last element had
// no comma after it, so that the next line can only close the array. ok is false for any other line.
type lockItem struct {
	table, str, open, noComma, ok bool
	key, val                      string
}

// lockLine reads the line l (trimmed, not empty, not a comment). Inside an array only a string or the closing
// bracket is a line, so that no key can hide in it; outside, a header, or key = value with a string, a bare number
// or boolean, or an array of strings, one line or opened here. A value with a triple quote, an array of anything but strings (an inline table in it) or a bare word that is no
// number or boolean is not read: cargo takes keys there that the line reader would miss.
func lockLine(l string, arr, need bool) lockItem {
	if arr {
		if l == "]" {
			return lockItem{ok: true}
		}
		_, tail, isStr := lockScan(l)
		tail = strings.TrimLeft(tail, lockBlank)
		comma := strings.HasPrefix(tail, ",")
		if comma {
			tail = tail[1:]
		}
		tail = strings.Trim(tail, lockEnd)
		return lockItem{open: true, noComma: !comma, ok: isStr && !need && (tail == "" || tail[:1] == "#")}
	}
	if l[:1] == "[" {
		return lockHeader(l)
	}
	k, v, found := lockPair(l)
	if !found || v == "" || strings.Contains(v, quote+quote+quote) || strings.Contains(v, lockSq+lockSq+lockSq) {
		return lockItem{}
	}
	if s, isStr := lockString(v); isStr {
		return lockItem{str: true, ok: true, key: k, val: s}
	}
	if v[:1] == "[" {
		if in := strings.Trim(v[1:], lockEnd); in == "" || in[:1] == "#" {
			return lockItem{open: true, ok: true, key: k}
		}
		return lockItem{ok: lockClosedArray(v), key: k}
	}
	return lockItem{ok: lockBareValue(v), key: k}
}

// lockClosedArray says whether v is an array of strings that closes on its line: commas between the strings (one may
// end the list) and only a comment after the closing bracket.
func lockClosedArray(v string) bool {
	rest, need := strings.TrimLeft(v[1:], lockBlank), false
	for rest != "" {
		if rest[:1] == "]" {
			rest = strings.Trim(rest[1:], lockEnd)
			return rest == "" || rest[:1] == "#"
		}
		if need || rest[:1] != quote && rest[:1] != lockSq || strings.HasPrefix(rest, strings.Repeat(rest[:1], 3)) {
			return false
		}
		end := strings.Index(rest[1:], rest[:1])
		if end < 0 || strings.Contains(rest[1:end+1], lockBs) {
			return false
		}
		rest = strings.TrimLeft(rest[end+2:], lockBlank)
		if strings.HasPrefix(rest, ",") {
			rest = strings.TrimLeft(rest[1:], lockBlank)
		} else {
			need = true
		}
	}
	return false
}

// lockBareValue says whether v (no string, no array) is true, false or a decimal number, with only a comment after it.
func lockBareValue(v string) bool {
	if i := strings.Index(v, "#"); i >= 0 {
		v = strings.Trim(v[:i], lockEnd)
	}
	return v == "true" || v == "false" || lockNumber.MatchString(v)
}

// lockHeader reads a table header: [name] or [[name]] with as many closing brackets as opening ones, a dotted bare
// name (no empty part), and only a comment after it.
func lockHeader(l string) lockItem {
	n := 1
	if strings.HasPrefix(l, "[[") {
		n = 2
	}
	end := strings.Index(l, "]")
	if end < 0 || !strings.HasPrefix(l[end:], strings.Repeat("]", n)) {
		return lockItem{}
	}
	name, rest := strings.Trim(l[n:end], lockBlank), strings.Trim(l[end+n:], lockEnd)
	return lockItem{table: true, ok: lockDotted(name) && (rest == "" || rest[:1] == "#")}
}

// lockDotted says whether name is a dotted bare key: bare parts, none of them empty.
func lockDotted(name string) bool {
	for _, p := range strings.Split(name, ".") {
		if p == "" || strings.Trim(p, lockBare) != "" {
			return false
		}
	}
	return true
}
