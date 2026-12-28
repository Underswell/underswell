package tdd

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// jvmTokens are the identifiers, punctuation marks and literals (jvmLiteral) of src, without comments, or why src is not read.
func jvmTokens(src string, kotlin bool) ([]string, error) {
	sc := &jvmScan{s: []rune(strings.TrimPrefix(src, string(rune(0xfeff)))), kotlin: kotlin}
	if !kotlin {
		sc.javaEscapes()
	}
	sc.code()
	if sc.problem != "" {
		return nil, errors.New(sc.problem)
	}
	return sc.out, nil
}

// code reads code to the end of the source or, in a template, to the brace that closes it, keeping none of a template.
func (sc *jvmScan) code() {
	depth, template := 0, sc.nest > 0
	blank, marks := string([]rune{32, 9, 10, 12, 13}), "(){}[]<>;,.@=!~?:+-*/&|^%"
	for sc.i < len(sc.s) {
		c, token := sc.s[sc.i], ""
		switch {
		case sc.at("//") || sc.at("/*"):
			sc.comment()
		case c == '"' || c == 39:
			sc.quotes(1)
			token = jvmLiteral
		case c == '$' && sc.kotlin: // the prefix of a multi-dollar string
			if n := sc.dollars(); sc.at(string('"')) {
				sc.quotes(n)
				token = jvmLiteral
			} else {
				sc.fail("a $ that starts no string")
			}
		case c == 96 && sc.kotlin:
			token = sc.quoted()
		case jvmStarts(c, sc.kotlin) || unicode.IsDigit(c):
			token = sc.word()
		case strings.ContainsRune(marks, c):
			sc.i++
			if template && c == '{' {
				depth++
			} else if template && c == '}' {
				if depth == 0 {
					return
				}
				depth--
			}
			token = string(c)
		case strings.ContainsRune(blank, c):
			sc.i++
		default:
			sc.fail(fmt.Sprintf("the character %U in the code", c))
		}
		if token != "" && !template {
			sc.out = append(sc.out, token)
		}
	}
	if template {
		sc.fail("an unterminated template")
	}
}
