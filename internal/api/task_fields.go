package api

import (
	"strings"
	"unicode/utf8"
)

// labelBytes caps a task's list label.
const labelBytes = 80

// label is a task's list label (there is no name column): the first line of its instruction that is not blank, without
// surrounding white space, cut to at most labelBytes bytes at a character boundary.
func label(instruction string) string {
	for _, line := range strings.Split(instruction, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			for len(line) > labelBytes {
				_, size := utf8.DecodeLastRuneInString(line)
				line = line[:len(line)-size]
			}
			return line
		}
	}
	return ""
}

// productOf is the model assignment key of a task's product: the one product of the set that takes its stored input,
// the engine's own selection, or empty when the set selects none.
func (i Installation) productOf(input []byte) string {
	p, err := i.Products.Select(input)
	if err != nil {
		return ""
	}
	return p.Key
}
