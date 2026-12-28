package tdd

import "strings"

// jvmLiteral is the one token of every string and character literal: no punctuation mark, name or keyword, so the token
// before a declaration keyword is the one the source has there.
const jvmLiteral = string('"')

// comment skips the comment that starts at the scan's place.
func (sc *jvmScan) comment() {
	if sc.at("//") {
		for sc.i < len(sc.s) && !sc.ends(sc.i) {
			sc.i++
		}
		return
	}
	sc.i += 2
	nest := 1
	for sc.i < len(sc.s) && nest > 0 {
		switch {
		case sc.at("*/"):
			nest, sc.i = nest-1, sc.i+2
		case sc.kotlin && sc.at("/*"):
			nest, sc.i = nest+1, sc.i+2
		default:
			sc.i++
		}
	}
	if nest > 0 {
		sc.fail("an unterminated comment")
	}
}

// quotes skips the literal at the scan's place; dollars is how many open a template in it. Kotlin's raw strings have
// no escapes, and only a literal of three quotes goes past its line.
func (sc *jvmScan) quotes(dollars int) {
	quote := string(sc.s[sc.i])
	if triple := strings.Repeat(string('"'), 3); sc.at(triple) {
		quote = triple
	}
	long := len(quote) == 3
	for sc.i += len(quote); sc.i < len(sc.s) && !sc.at(quote); {
		c := sc.s[sc.i]
		switch {
		case !long && (sc.ends(sc.i) || c == 92 && sc.ends(sc.i+1)):
			sc.fail("a literal that does not end on its line")
		case c == 92 && !(sc.kotlin && long):
			sc.i += 2
		case sc.kotlin && quote[0] == '"' && c == '$':
			switch n := sc.dollars(); {
			case n >= dollars && sc.at("{"):
				sc.template()
			case n >= dollars && sc.at(string(rune(96))): // a quoted name, which may hold the literal's quote
				sc.quoted()
			}
		default:
			sc.i++
		}
	}
	if sc.i >= len(sc.s) {
		sc.fail("an unterminated literal")
	}
	sc.i += len(quote)
	for long && sc.kotlin && sc.i < len(sc.s) && sc.s[sc.i] == '"' { // quotes that end a raw string belong to it
		sc.i++
	}
}

// dollars passes the "$" at the scan's place and says how many they are.
func (sc *jvmScan) dollars() int {
	n := 0
	for ; sc.i < len(sc.s) && sc.s[sc.i] == '$'; sc.i++ {
		n++
	}
	return n
}

// template reads the code of the template whose brace is at the scan's place, to a bounded depth.
func (sc *jvmScan) template() {
	if sc.nest++; sc.nest > 32 {
		sc.fail("templates nested deeper than 32")
		return
	}
	sc.i++
	sc.code()
	sc.nest--
}
