package engine

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"underswell/internal/termobs"
)

// lastWords ends the reason of a run that ended without a commit: the agent's last message as the observation
// screens it (internal/termobs), from one capped read of the identity's stdout as logTerminal reads it. The text
// is the agent's, untrusted: it is only quoted.
func (e *Engine) lastWords(ctx context.Context, a *attempt) string {
	dec, err := termobs.NewDecoder(e.runtimeOn(a).Runtime.Name())
	if err != nil {
		return "; its last message is unavailable: unknown runtime"
	}
	code, _ := e.readIdentity(ctx, a, dec.Line)
	return wordsOf(dec.Observation(a.id, code))
}

// wordsOf is the reason's end for one observation: the message quoted, at most its last 400 bytes; or that the
// terminal filter omitted it; or that there was none; or why the read could not show one.
func wordsOf(o termobs.Observation) string {
	switch {
	case o.Message == termobs.MessageOmitted:
		return "; last message omitted by the terminal filter (not shown safe)"
	case o.Message == termobs.MessageNone && o.Coverage != termobs.Complete:
		return "; its last message is unavailable: " + strings.TrimPrefix(o.Coverage, "incomplete: ")
	case o.Message == termobs.MessageNone:
		return "; it left no message"
	}
	return fmt.Sprintf("; its last message: %q", excerpt(o.LastMessage))
}

// excerpt is the last 400 bytes of s, cut on a rune boundary, every control character a space.
func excerpt(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if len(s) > 400 {
		s = s[len(s)-400:]
		for len(s) > 0 && !utf8.RuneStart(s[0]) {
			s = s[1:]
		}
	}
	return strings.TrimSpace(s)
}
