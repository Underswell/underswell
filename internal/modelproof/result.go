// Package modelproof is the proof of a model name before it is kept: one turn, with one allowed tool and a
// fresh word, and what the server saw of it.
package modelproof

import (
	"strings"
	"unicode"
)

// The results of a proof, as model_proofs keeps them.
const (
	Works       = "works"
	NoTool      = "no-tool"
	OtherModel  = "other-model"
	NoSuchModel = "no-such-model"
	Cut         = "cut"
	NoAnswer    = "no-answer"
	Failed      = "failed"
)

// Seen is what the server saw of the turn.
type Seen struct {
	Calls       int      // calls of the tool that reached the server
	Words       []string // the word of each call
	Ended       bool     // the CLI's own explicit successful end, on a whole stream
	Exit        int      // the observed exit code
	OtherModel  bool     // the watch saw another model answer
	NoSuchModel bool     // the provider's own known code or words
	TimedOut    bool
	Said        string // the provider's words, with secrets already out
}

// Result is the proof's result for a turn asked with word.
func Result(s Seen, word string) string {
	switch {
	case s.OtherModel:
		return OtherModel
	case s.NoSuchModel:
		return NoSuchModel
	case s.TimedOut:
		return NoAnswer
	case !s.Ended || s.Exit != 0:
		return Failed
	case s.Calls == 0:
		return NoTool
	case s.Calls != 1 || len(s.Words) != 1 || s.Words[0] != word:
		return Failed
	}
	return Works
}

// Words is the provider's words as kept and shown: no control or direction marks, at most 300 characters.
func Words(said string) string {
	r := []rune(strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return ' '
		}
		return c
	}, said)))
	return string(r[:min(len(r), 300)])
}
