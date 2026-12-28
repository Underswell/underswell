package prep

import (
	"strconv"
	"strings"
)

const (
	// lockBlank is what TOML calls white space: a space or a tab (a Cargo.lock written by hand may use either around the equals sign).
	lockBlank = " " + string(rune(9))
	// lockEnd is lockBlank and the carriage return of a file with Windows line ends.
	lockEnd = lockBlank + string(rune(13))
	// lockBare are the characters of a bare TOML key.
	lockBare = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"
	lockSq   = string(rune(39))
	lockBs   = string(rune(92))
	// lockBom is the UTF-8 byte order mark that a TOML reader, cargo's among them, skips at the very start of a file.
	lockBom = string(rune(0xFEFF))
)

// LockError is a refusal of the Cargo.lock reader: the 1-based Line, a short What and the full Msg.
type LockError struct {
	Line int
	What string
	Msg  string
}

func (e *LockError) Error() string { return e.Msg }

// lockSyntax refuses line n of a Cargo.lock that is not plain TOML, naming it (R-1: a source in a form the reader does
// not know must not pass as if it had none).
func lockSyntax(n int, l string) error {
	if len(l) > 60 {
		l = l[:60] + "..."
	}
	return &LockError{Line: n, What: "a Cargo.lock line the reader does not take", Msg: "prep: line " + strconv.Itoa(n) + " of Cargo.lock is not plain TOML that Underswell reads (" + l +
		"): cargo writes one key = value per line, a string between quotes with no escape, and tables as [[package]]"}
}

// lockPair splits key = value: a bare or quoted key (no escape), any blanks around the equals sign. ok is false for
// anything else, such as a dotted key or no equals sign.
func lockPair(l string) (key, val string, ok bool) {
	rest := ""
	if q := l[:1]; q == quote || q == lockSq {
		end := strings.Index(l[1:], q)
		if end < 0 || strings.Contains(l[1:end+1], lockBs) {
			return "", "", false
		}
		key, rest = l[1:end+1], l[end+2:]
	} else {
		end := strings.IndexAny(l, lockBlank+"=")
		if end < 1 || strings.Trim(l[:end], lockBare) != "" {
			return "", "", false
		}
		key, rest = l[:end], l[end:]
	}
	rest = strings.TrimLeft(rest, lockBlank)
	if !strings.HasPrefix(rest, "=") {
		return "", "", false
	}
	return key, strings.Trim(rest[1:], lockEnd), true
}

// lockString reads a one-line string, basic or literal, with no escape or triple quote; only a comment may follow.
func lockString(v string) (string, bool) {
	s, tail, ok := lockScan(v)
	tail = strings.Trim(tail, lockBlank)
	return s, ok && (tail == "" || tail[:1] == "#")
}

// lockScan reads a one-line string, basic or literal, with no escape or triple quote, at the start of v: it gives the
// text and what follows the closing quote.
func lockScan(v string) (text, rest string, ok bool) {
	if v == "" || v[:1] != quote && v[:1] != lockSq || strings.HasPrefix(v, strings.Repeat(v[:1], 3)) {
		return "", "", false
	}
	end := strings.Index(v[1:], v[:1])
	if end < 0 || strings.Contains(v[1:end+1], lockBs) {
		return "", "", false
	}
	return v[1 : end+1], v[end+2:], true
}
