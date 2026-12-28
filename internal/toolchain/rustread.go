package toolchain

import "strings"

const (
	// rustBlank is what TOML calls white space: a space or a tab.
	rustBlank = " " + string(rune(9))
	rustSq    = string(rune(39))
	rustBs    = string(rune(92))
	// rustBom is the UTF-8 byte order mark: TOML readers, cargo's among them, skip one at the very start of a file.
	rustBom = string(rune(0xFEFF))
	// rustBare are the characters of a bare TOML key.
	rustBare = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"
	// rustValue are the characters of a bare value in an inline table (true, false, a number).
	rustValue = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-+."
)

// rustScan reads a one-line string, basic or literal, at the start of v, with no escape, no triple quote and no empty
// value; it gives the text and what follows the closing quote.
func rustScan(v string) (text, rest string, ok bool) {
	if v == "" || v[:1] != dq && v[:1] != rustSq || strings.HasPrefix(v, strings.Repeat(v[:1], 3)) {
		return "", "", false
	}
	end := strings.Index(v[1:], v[:1])
	if end < 1 || strings.Contains(v[1:end+1], rustBs) {
		return "", "", false
	}
	return v[1 : end+1], v[end+2:], true
}

// rustString reads a one-line string value, basic or literal, with no escape and no triple quote; only a comment may follow.
func rustString(v string) (string, bool) {
	s, tail, ok := rustScan(v)
	tail = strings.Trim(tail, rustBlank)
	return s, ok && (tail == "" || tail[:1] == "#")
}
