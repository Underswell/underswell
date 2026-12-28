package tdd

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// observerNgQuote is how much of the compiler's text an error quotes.
const observerNgQuote = 1500

// observerNgSaid is how much of the output of "ng test" is kept, from its start, where the build reports.
const observerNgSaid = 64 << 10

// observerNg is one run of "ng test": it passes the runner's output on and keeps its start. A nil one changes nothing.
type observerNg struct {
	said []byte
	to   io.Writer
}

func (n *observerNg) Write(p []byte) (int, error) {
	n.said = append(n.said, p[:min(len(p), observerNgSaid-len(n.said))]...)
	return n.to.Write(p)
}

// tee gives the writers of the runner step.
func (n *observerNg) tee(out, errOut io.Writer) (io.Writer, io.Writer) {
	if n == nil {
		return out, errOut
	}
	n.to = errOut
	return n, n
}

// noReport names a build that failed and quotes the compiler from its first error, without control characters.
func (n *observerNg) noReport(exit int) error {
	text := string(n.said)
	message := fmt.Sprintf("ng test wrote no report (exit code %d)", exit)
	if strings.Contains(text, "Application bundle generation failed") {
		message += ": the specs did not compile"
		if i := strings.Index(text, "[ERROR]"); i >= 0 {
			quote := strings.Map(func(r rune) rune {
				if r != 10 && (r < 32 || r >= 127 && r < 160) {
					return -1
				}
				return r
			}, text[i:min(len(text), i+observerNgQuote)])
			message += ": " + strings.TrimSpace(strings.ToValidUTF8(quote, ""))
		}
	}
	return errors.New(message)
}
